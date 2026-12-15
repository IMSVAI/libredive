package whisper

import (
	"context"
	"crypto/tls"
	"io"
	"strings"

	pb "cloud.google.com/go/speech/apiv1/speechpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func googleError(code codes.Code) error {
	switch code {
	case codes.Unauthenticated, codes.PermissionDenied:
		return errAuth
	case codes.InvalidArgument:
		return errInput
	case codes.ResourceExhausted:
		return errQuota
	default:
		return errNetwork
	}
}
func (c *cloudSession) google(ctx context.Context) (*recognition, error) {
	conn, err := grpc.NewClient(c.endpoint, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})))
	if err != nil {
		return nil, errNetwork
	}
	r, err := c.googleStream(ctx, pb.NewSpeechClient(conn))
	if err != nil {
		conn.Close()
		return nil, err
	}
	r.close = func() { conn.Close() }
	return r, nil
}
func (c *cloudSession) googleStream(ctx context.Context, client pb.SpeechClient) (*recognition, error) {
	rpc, err := client.StreamingRecognize(metadata.AppendToOutgoingContext(ctx, "x-goog-api-key", c.key))
	if err != nil {
		return nil, googleError(status.Code(err))
	}
	cfg := &pb.StreamingRecognitionConfig{InterimResults: true, Config: &pb.RecognitionConfig{Encoding: pb.RecognitionConfig_LINEAR16, SampleRateHertz: 16000, LanguageCode: c.Language, EnableAutomaticPunctuation: true}}
	if err = rpc.Send(&pb.StreamingRecognizeRequest{StreamingRequest: &pb.StreamingRecognizeRequest_StreamingConfig{StreamingConfig: cfg}}); err != nil && err != io.EOF {
		return nil, googleError(status.Code(err))
	}
	r := &recognition{send: func(data []byte) error {
		if data == nil {
			return rpc.CloseSend()
		}
		return rpc.Send(&pb.StreamingRecognizeRequest{StreamingRequest: &pb.StreamingRecognizeRequest_AudioContent{AudioContent: data}})
	}}
	r.read(func(partial func(string)) (string, error) {
		var final string
		for {
			msg, err := rpc.Recv()
			if err == io.EOF {
				return final, nil
			}
			if err != nil {
				return "", googleError(status.Code(err))
			}
			if e := msg.GetError(); e != nil {
				return "", googleError(codes.Code(e.Code))
			}
			var interim string
			for _, v := range msg.Results {
				if len(v.Alternatives) == 0 {
					continue
				}
				text := v.Alternatives[0].Transcript
				if v.IsFinal {
					final = strings.TrimSpace(final + " " + text)
				} else {
					interim += " " + text
				}
			}
			partial(final + interim)
		}
	})
	return r, nil
}
