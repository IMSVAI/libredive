package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/IMSVAI/libredive/internal/paddock"
)

type mainConfigFixture struct {
	calls      []string
	reject     string
	afterModel json.RawMessage
}

func (f *mainConfigFixture) Config(_ context.Context, name, id string, value any) (paddock.Snapshot, error) {
	f.calls = append(f.calls, name+"/"+id+"="+value.(string))
	if id == f.reject {
		return paddock.Snapshot{}, errors.New("unavailable")
	}
	if len(f.calls) == 1 {
		return paddock.Snapshot{ConfigOptions: f.afterModel}, nil
	}
	return paddock.Snapshot{ConfigOptions: json.RawMessage(`[{"id":"effort","currentValue":"low"}]`)}, nil
}

func TestMainDefaults(t *testing.T) {
	const codex = `[{"id":"model","currentValue":"astra","options":[
 {"value":"gpt-6.2-terra"},{"value":"gpt-7.1-astra"},
 {"group":"more","options":[{"value":"gpt-6.11-terra"},{"value":"gpt-6.9-terra"},{"value":"gpt-8-terracotta"}]}]},
 {"id":"effort","currentValue":"high","options":[{"value":"low"}]}]`
	const claude = `[{"id":"provider","category":"model","currentValue":"opus","options":[{"name":"Default (recommended)","value":"auto"},{"value":"opus"}]},
 {"id":"thinking","options":[{"value":"low"}]}]`
	const updated = `[{"id":"reasoning_effort","options":[{"name":"Low Thinking","value":"light"}]}]`
	for _, tc := range []struct {
		name, image, action, raw, reject string
		want                             []string
	}{
		{"numeric grouped Terra", "codex", "create", codex, "", []string{"main/model=gpt-6.11-terra", "main/reasoning_effort=light"}},
		{"Claude advertised default", "claude", "create", claude, "", []string{"main/provider=auto", "main/reasoning_effort=light"}},
		{"model rejected", "claude", "create", claude, "provider", []string{"main/provider=auto", "main/thinking=low"}},
		{"effort rejected", "codex", "create", codex, "reasoning_effort", []string{"main/model=gpt-6.11-terra", "main/reasoning_effort=light"}},
		{"no Terra", "codex", "create", `[{"id":"model","options":[{"value":"astra"}]},{"id":"thought_level","options":[{"value":"low"}]}]`, "", []string{"main/thought_level=low"}},
		{"already selected", "claude", "create", `[{"id":"model","currentValue":"default","options":[{"value":"default"}]},{"id":"effort","currentValue":"low","options":[{"value":"low"}]}]`, "", nil},
		{"display versions", "codex", "create", `[{"id":"model","options":[{"value":"a","name":"Terra 6.11.2"},{"value":"b","name":"Terra 6.11.10"}]}]`, "model", []string{"main/model=b"}},
		{"no settings", "claude", "create", "[]", "", nil},
		{"other harness", "opencode", "create", claude, "", nil},
		{"restore", "codex", "load", codex, "", nil},
		{"restart", "claude", "start", claude, "", nil},
		{"reset", "claude", "reset", claude, "", nil},
		{"switch", "codex", "switch", codex, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &mainConfigFixture{reject: tc.reject, afterModel: json.RawMessage(updated)}
			i := paddock.Instance{Name: "main", Image: tc.image, ConfigOptions: json.RawMessage(tc.raw)}
			applyMainDefaults(context.Background(), f, tc.action, &i)
			if !slices.Equal(f.calls, tc.want) {
				t.Fatalf("got %v, want %v", f.calls, tc.want)
			}
			if len(tc.want) == 0 && string(i.ConfigOptions) != tc.raw {
				t.Fatal("changed existing options")
			}
			if tc.reject == "reasoning_effort" && string(i.ConfigOptions) != updated {
				t.Fatal("lost last accepted snapshot")
			}
		})
	}
}
