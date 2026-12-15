package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const claudeUsageSample = `You are currently using your subscription to power your Claude Code usage

Current session: 72% used · resets Nov 21, 6:30am (UTC)
Current week (all models): 9% used · resets Nov 27, 5am (UTC)
Current week (Fable): 0% used · resets Nov 27, 5am (UTC)

What's contributing to your usage?
Last 24h · 835 requests · 3 sessions
  87%  Start fresh when you switch tasks · run /clear
`

func TestParseClaudeUsage(t *testing.T) {
	usage := parseClaudeUsage(claudeUsageSample, time.Now())
	if !usage.Available || len(usage.Windows) != 3 {
		t.Fatalf("usage %+v", usage)
	}
	first := usage.Windows[0]
	if first.Name != "Current session" || first.UsedPercent != 72 || first.Resets != "Nov 21, 6:30am (UTC)" {
		t.Errorf("session %+v", first)
	}
	if usage.Windows[1].Name != "Current week (all models)" || usage.Windows[1].UsedPercent != 9 {
		t.Errorf("week %+v", usage.Windows[1])
	}
	if !strings.Contains(usage.Note, "subscription") {
		t.Errorf("note %q", usage.Note)
	}
	// The tips below the limits ("87%  Start fresh…") are not limits.
	if none := parseClaudeUsage("You are using an API key\n87%  Start fresh\n", time.Now()); none.Available || none.Note == "" {
		t.Errorf("no limits %+v", none)
	}
}

func writeRollout(t *testing.T, home, day, name string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(home, "sessions", day)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCodexRolloutUsage(t *testing.T) {
	home := t.TempDir()
	if usage := codexRolloutUsage(home); usage.Available || !strings.Contains(usage.Note, "No Codex sessions") {
		t.Errorf("no sessions: %+v", usage)
	}
	old := writeRollout(t, home, "2026/11/18", "rollout-a.jsonl",
		`{"timestamp":"2026-11-18T01:00:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":10.0,"window_minutes":10080,"resets_at":1795405413},"plan_type":"plus"}}}`)
	os.Chtimes(old, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	writeRollout(t, home, "2026/11/19", "rollout-b.jsonl",
		`{"timestamp":"2026-11-19T00:00:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":40.4,"window_minutes":300,"resets_at":1795300000},"secondary":{"used_percent":45.0,"window_minutes":10080,"resets_at":1795405413},"plan_type":"prolite"}}}`,
		`{"timestamp":"2026-11-19T00:01:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":null}}`,
		`not json "rate_limits"`)
	usage := codexRolloutUsage(home)
	if !usage.Available || usage.Plan != "prolite" || len(usage.Windows) != 2 || usage.AsOf == nil || !usage.AsOf.Equal(time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("usage %+v", usage)
	}
	if usage.Windows[0].Name != "5 hours" || usage.Windows[0].UsedPercent != 40 || usage.Windows[1].Name != "Week" || usage.Windows[1].UsedPercent != 45 {
		t.Errorf("windows %+v", usage.Windows)
	}
}
