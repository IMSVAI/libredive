package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/mcp"
	"github.com/IMSVAI/libredive/internal/winsecret"
)

func imageURL(shot object) object {
	return object{"type": "image_url", "image_url": object{"url": "data:" + str(shot, "mimeType") + ";base64," + str(shot, "data")}}
}
func (l *lane) completion(ctx context.Context, msgs, tools []object) (object, error) {
	c := l.cfg
	failure := errors.New("Interface API request failed")
	body, err := json.Marshal(object{"model": c.APIModel, "messages": msgs, "tools": tools})
	if err != nil || len(body) > 32<<20 {
		return nil, failure
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, failure
	}
	req.Header.Set("Content-Type", "application/json")
	if len(c.Key) > 0 {
		key, err := winsecret.Protect(c.Key, true)
		if err != nil {
			return nil, errors.New("replace the saved Interface API key")
		}
		defer clear(key)
		req.Header.Set("Authorization", "Bearer "+string(key))
	}
	client := http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, failure
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, errors.New("Interface API authentication failed")
	}
	if res.StatusCode != 200 {
		return nil, failure
	}
	var out struct{ Choices []struct{ Message object } }
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&out) != nil || len(out.Choices) == 0 || out.Choices[0].Message["role"] != "assistant" {
		return nil, failure
	}
	return out.Choices[0].Message, nil
}
func (l *lane) complete(ctx context.Context, j *job, d device, task string, shot object) (string, error) {
	if j.fresh {
		l.history = nil
	}
	msgs := []object{{"role": "system", "content": interfaceGuide}}
	msgs = append(msgs, l.history...)
	msgs = append(msgs, object{"role": "user", "content": []object{{"type": "text", "text": task}, imageURL(shot)}})
	var defs []object
	for _, t := range mcp.RoleTools("interface") {
		defs = append(defs, object{"type": "function", "function": object{"name": t["name"], "description": t["description"], "parameters": t["inputSchema"]}})
	}
	finish := func(result string) (string, error) {
		if strings.TrimSpace(result) == "" || len(result) > 32768 {
			return "", errors.New("invalid Interface reply")
		}
		l.history = append(l.history, object{"role": "user", "content": task}, object{"role": "assistant", "content": result})
		if len(l.history) > 16 {
			l.history = l.history[2:]
		}
		return result, nil
	}
	for range 32 {
		msg, err := l.completion(ctx, msgs, defs)
		if err != nil {
			return "", err
		}
		l.show(j, str(msg, "content"), false)
		calls, _ := msg["tool_calls"].([]any)
		if len(calls) == 0 {
			return finish(str(msg, "content"))
		}
		if len(calls) > 16 {
			return "", errors.New("too many tool calls")
		}
		msgs = append(msgs, msg)
		var images []object
		for _, raw := range calls {
			call, _ := raw.(object)
			fn := child(call, "function")
			var args object
			name := str(fn, "name")
			if str(call, "id") == "" || json.Unmarshal([]byte(str(fn, "arguments")), &args) != nil || args == nil {
				return "", errors.New("invalid tool call")
			}
			if ctx.Err() != nil || l.h.current(j.chat) != j.session {
				return "", errors.New("request cancelled")
			}
			if name == "send_to_main" {
				if args["requestId"] != j.id {
					return "", errors.New("mismatched request")
				}
				return finish(str(args, "message"))
			}
			parts, err := d.Call(name, args)
			text := "Tool failed"
			if err == nil {
				text = ""
				for _, p := range parts {
					if p["type"] == "image" {
						images = append(images, imageURL(p))
						text += " Screenshot follows."
					} else {
						text += str(p, "text")
					}
				}
			}
			msgs = append(msgs, object{"role": "tool", "tool_call_id": call["id"], "content": text})
		}
		if len(images) > 0 {
			msgs = append(msgs, object{"role": "user", "content": images})
		}
	}
	return "", errors.New("Interface exceeded its tool limit")
}
