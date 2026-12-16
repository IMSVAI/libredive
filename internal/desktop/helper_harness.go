package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/IMSVAI/libredive/internal/paddock"
)

func optionID(s paddock.Snapshot, field string) string {
	for _, opt := range options(s.ConfigOptions, s.Modes).([]object) {
		for _, key := range []string{"id", "category"} {
			switch strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(str(opt, key))) {
			case "model", "modelid":
				if field == "model" {
					return str(opt, "id")
				}
			case "effort", "reasoningeffort", "thoughtlevel", "thinkinglevel", "thinking", "reasoning":
				if field == "effort" {
					return str(opt, "id")
				}
			}
		}
	}
	return ""
}
func (l *lane) ensure(ctx context.Context, fresh bool) error {
	if l.live {
		if !fresh {
			if _, err := l.h.client.State(ctx, l.name()); err == nil {
				return nil
			}
		}
		if err := l.stop(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(l.dir, 0700); err != nil {
		return err
	}
	if err := writeGeneratedGuide(l.dir, "AGENTS.md", l.guide()+"\n"); err != nil {
		return err
	}
	if err := writeGeneratedGuide(l.dir, "CLAUDE.md", "@AGENTS.md\n"); err != nil {
		return err
	}
	session := l.cfg.Session
	if fresh {
		session = ""
	}
	i, err := l.h.client.Open(ctx, l.name(), l.cfg.Image, l.dir, session)
	if err != nil && session != "" && ctx.Err() == nil {
		// A harness without session/load support needs a new conversation.
		i, err = l.h.client.Open(ctx, l.name(), l.cfg.Image, l.dir, "")
	}
	if err != nil {
		return err
	}
	l.live = true
	s := paddock.Snapshot{ConfigOptions: i.ConfigOptions, Modes: i.Modes}
	for _, f := range []string{"model", "effort"} {
		v := l.cfg.Model
		if f == "effort" {
			v = l.cfg.Effort
		}
		if v == "" {
			continue
		}
		id := optionID(s, f)
		if id == "" {
			l.stop()
			return errors.New("unsupported " + f)
		}
		s, err = l.h.client.Config(ctx, l.name(), id, v)
		if err != nil {
			l.stop()
			return err
		}
	}
	l.cfg.Session = i.SessionID
	if err = l.save(l.cfg); err != nil {
		l.stop()
		return err
	}
	return nil
}
func (l *lane) harness(ctx context.Context, j *job, parts []object) (string, error) {
	name := l.name()
	snap, err := l.h.client.State(ctx, name)
	failed := errors.New("helper turn failed")
	if err != nil || snap.Turn == "running" || len(snap.Queue) > 0 {
		return "", failed
	}
	if _, err = l.h.client.Turn(ctx, name, parts, false); err != nil {
		l.stop()
		return "", failed
	}
	var result strings.Builder
	complete := errors.New("completed")
	blocked := errors.New("helper needs permission. Ask the user before continuing")
	err = l.h.client.Events(ctx, name, snap.LastSequence, true, func(e paddock.Event) error {
		var msg struct {
			Method string
			Params object
		}
		if json.Unmarshal(e.Payload, &msg) != nil {
			return failed
		}
		switch msg.Method {
		case "session/request_permission":
			return blocked
		case "session/update":
			u := child(msg.Params, "update")
			if u["sessionUpdate"] == "agent_message_chunk" && result.Len() < 32768 {
				t, _ := textOf(u["content"])
				l.show(j, t, true)
				result.WriteString(t)
			}
		case "paddock/process":
			if msg.Params["state"] == "exited" {
				return failed
			}
		case "paddock/turn":
			switch msg.Params["state"] {
			case "completed":
				return complete
			case "failed", "cancelled":
				return failed
			}
		}
		return nil
	})
	if err == complete {
		return result.String(), nil
	}
	l.stop()
	if err == blocked {
		return "", blocked
	}
	return "", failed
}
