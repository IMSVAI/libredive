// Adapted from imrs-base/internal/server/usage.go.
package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The Usage tab: how much of their plans the Claude and Codex accounts on
// this computer have used. Only official sources, and libredive never reads
// a token itself:
//   - Codex writes its rate limits into its own session files
//     (~/.codex/sessions/**/rollout-*.jsonl) as it works; reading the newest
//     is free. A refresh asks `codex app-server` (account/rateLimits/read),
//     which calls home with Codex's own sign-in.
//   - Claude Code prints the plan's limits for `claude -p /usage`.
// Both CLIs are this account's: each base shows its own computer's.

const (
	usageClaudeTTL = 5 * time.Minute
	usageMinGap    = 30 * time.Second
	usageTimeout   = 60 * time.Second
)

// UsageWindow is one limit: how much of it is used and when it resets.
type UsageWindow struct {
	Name          string `json:"name"`
	UsedPercent   int    `json:"usedPercent"`
	WindowMinutes int64  `json:"windowMinutes,omitempty"`
	// ResetsAt is Unix seconds when known; Resets is the CLI's own words.
	ResetsAt int64  `json:"resetsAt,omitempty"`
	Resets   string `json:"resets,omitempty"`
}

// AgentUsage is one CLI's account usage, or why it is not known.
type AgentUsage struct {
	Available  bool          `json:"available"`
	Plan       string        `json:"plan,omitempty"`
	Windows    []UsageWindow `json:"windows,omitempty"`
	AsOf       *time.Time    `json:"asOf,omitempty"`
	Source     string        `json:"source,omitempty"`
	Note       string        `json:"note,omitempty"`
	probeError bool
}

type usageCache struct {
	mu          sync.Mutex
	claude      AgentUsage
	claudeAt    time.Time
	codexFresh  AgentUsage
	codexAt     time.Time
	lastRefresh time.Time
}

func (s *Backend) readUsage(ctx context.Context, refresh bool) map[string]AgentUsage {
	state := &s.usage
	state.mu.Lock()
	defer state.mu.Unlock()
	now := time.Now()
	if refresh && now.Sub(state.lastRefresh) < usageMinGap {
		refresh = false
	}
	if refresh {
		state.lastRefresh = now
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()

	if refresh || state.claudeAt.IsZero() || now.Sub(state.claudeAt) > usageClaudeTTL {
		state.claude = claudeUsage(ctx)
		state.claudeAt = now
	}
	codex := codexRolloutUsage(codexHome())
	if refresh {
		if fresh := codexAppServerUsage(ctx); fresh.Available {
			state.codexFresh, state.codexAt = fresh, now
		} else if !codex.Available {
			codex = fresh
		}
	}
	// A fresher answer from the app-server wins over the session files.
	if state.codexFresh.Available && (codex.AsOf == nil || state.codexFresh.AsOf.After(*codex.AsOf)) {
		codex = state.codexFresh
	}
	return map[string]AgentUsage{"claude": state.claude, "codex": codex, "antigravity": antigravityUsage(), "grok": grokUsage()}
}

func antigravityUsage() AgentUsage {
	return AgentUsage{Note: "See the agy CLI interactive /usage panel for limits."}
}
func grokUsage() AgentUsage { return AgentUsage{Note: "Grok Build does not report plan limits."} }
func codexHome() string {
	if home := os.Getenv("CODEX_HOME"); home != "" {
		return home
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}

// rolloutLimits is the rate_limits object Codex writes with each token count.
type rolloutLimits struct {
	Primary   *rolloutWindow `json:"primary"`
	Secondary *rolloutWindow `json:"secondary"`
	PlanType  string         `json:"plan_type"`
}

type rolloutWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int64   `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

// codexRolloutUsage reads the newest rate limits Codex wrote into its
// session files.
func codexRolloutUsage(home string) AgentUsage {
	files := newestRollouts(filepath.Join(home, "sessions"), 5)
	for _, file := range files {
		limits, at, ok := lastRolloutLimits(file)
		if !ok {
			continue
		}
		usage := AgentUsage{Available: true, Plan: limits.PlanType, Source: "Codex session files", AsOf: &at}
		for _, window := range []*rolloutWindow{limits.Primary, limits.Secondary} {
			if window != nil {
				usage.Windows = append(usage.Windows, UsageWindow{Name: windowName(window.WindowMinutes), UsedPercent: int(window.UsedPercent + 0.5), WindowMinutes: window.WindowMinutes, ResetsAt: window.ResetsAt})
			}
		}
		return usage
	}
	if _, err := os.Stat(filepath.Join(home, "sessions")); err != nil {
		return AgentUsage{Note: "No Codex sessions on this computer yet."}
	}
	return AgentUsage{Note: "Codex has not reported its limits yet; it does once it works. Refresh asks it directly."}
}

// newestRollouts lists up to n rollout files, newest first.
func newestRollouts(root string, n int) []string {
	type item struct {
		path string
		mod  time.Time
	}
	var items []item
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasPrefix(entry.Name(), "rollout-") || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			items = append(items, item{path, info.ModTime()})
		}
		return nil
	})
	sort.Slice(items, func(i, j int) bool { return items[i].mod.After(items[j].mod) })
	var out []string
	for i := 0; i < len(items) && i < n; i++ {
		out = append(out, items[i].path)
	}
	return out
}

// lastRolloutLimits finds the last rate_limits in one rollout file, with
// the time of its line.
func lastRolloutLimits(path string) (rolloutLimits, time.Time, bool) {
	file, err := os.Open(path)
	if err != nil {
		return rolloutLimits{}, time.Time{}, false
	}
	defer file.Close()
	var found rolloutLimits
	var at time.Time
	ok := false
	reader := bufio.NewReaderSize(file, 1<<16)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && strings.Contains(string(line), `"rate_limits"`) {
			var entry struct {
				Timestamp time.Time       `json:"timestamp"`
				Payload   json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(line, &entry) == nil {
				var payload struct {
					RateLimits *rolloutLimits `json:"rate_limits"`
				}
				if json.Unmarshal(entry.Payload, &payload) == nil && payload.RateLimits != nil && (payload.RateLimits.Primary != nil || payload.RateLimits.Secondary != nil) {
					found, at, ok = *payload.RateLimits, entry.Timestamp, true
				}
			}
		}
		if err != nil {
			break
		}
	}
	if ok && at.IsZero() {
		if info, err := os.Stat(path); err == nil {
			at = info.ModTime()
		}
	}
	return found, at, ok
}

func windowName(minutes int64) string {
	switch {
	case minutes == 300:
		return "5 hours"
	case minutes == 10080:
		return "Week"
	case minutes > 0 && minutes%1440 == 0:
		return strconv.FormatInt(minutes/1440, 10) + " days"
	case minutes > 0 && minutes%60 == 0:
		return strconv.FormatInt(minutes/60, 10) + " hours"
	case minutes > 0:
		return strconv.FormatInt(minutes, 10) + " minutes"
	}
	return "Limit"
}

// codexAppServerUsage asks `codex app-server` for the account's limits now.
func codexAppServerUsage(ctx context.Context) AgentUsage {
	binary, err := exec.LookPath("codex")
	if err != nil {
		return AgentUsage{Note: "Codex is not installed on this computer."}
	}
	cmd := exec.CommandContext(ctx, binary, "app-server")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = os.TempDir()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return AgentUsage{probeError: true, Note: "Could not ask Codex."}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return AgentUsage{probeError: true, Note: "Could not ask Codex."}
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return AgentUsage{probeError: true, Note: "Could not start Codex."}
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	send := func(message map[string]any) error {
		data, _ := json.Marshal(message)
		_, err := stdin.Write(append(data, '\n'))
		return err
	}
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 1<<16), 4<<20)
	answer := func(id int) (json.RawMessage, error) {
		for lines.Scan() {
			var reply struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(lines.Bytes(), &reply) != nil || reply.ID == nil || *reply.ID != id {
				continue
			}
			if reply.Error != nil {
				return nil, errors.New(reply.Error.Message)
			}
			return reply.Result, nil
		}
		return nil, errors.New("codex app-server ended without an answer")
	}
	if send(map[string]any{"id": 1, "method": "initialize", "params": map[string]any{"clientInfo": map[string]string{"name": "libredive", "version": "1"}}}) != nil {
		return AgentUsage{probeError: true, Note: "Could not ask Codex."}
	}
	if _, err := answer(1); err != nil {
		return AgentUsage{probeError: true, Note: "Codex did not answer: " + limitWords(err.Error())}
	}
	_ = send(map[string]any{"method": "initialized"})
	if send(map[string]any{"id": 2, "method": "account/rateLimits/read"}) != nil {
		return AgentUsage{probeError: true, Note: "Could not ask Codex."}
	}
	result, err := answer(2)
	if err != nil {
		return AgentUsage{probeError: true, Note: "Codex could not read its limits: " + limitWords(err.Error())}
	}
	var read struct {
		RateLimits struct {
			PlanType string `json:"planType"`
			Primary  *struct {
				UsedPercent        int   `json:"usedPercent"`
				WindowDurationMins int64 `json:"windowDurationMins"`
				ResetsAt           int64 `json:"resetsAt"`
			} `json:"primary"`
			Secondary *struct {
				UsedPercent        int   `json:"usedPercent"`
				WindowDurationMins int64 `json:"windowDurationMins"`
				ResetsAt           int64 `json:"resetsAt"`
			} `json:"secondary"`
		} `json:"rateLimits"`
	}
	if json.Unmarshal(result, &read) != nil {
		return AgentUsage{probeError: true, Note: "Codex answered in a form libredive does not recognize."}
	}
	now := time.Now()
	usage := AgentUsage{Available: true, Plan: read.RateLimits.PlanType, Source: "codex app-server", AsOf: &now}
	for _, window := range []*struct {
		UsedPercent        int   `json:"usedPercent"`
		WindowDurationMins int64 `json:"windowDurationMins"`
		ResetsAt           int64 `json:"resetsAt"`
	}{read.RateLimits.Primary, read.RateLimits.Secondary} {
		if window != nil {
			usage.Windows = append(usage.Windows, UsageWindow{Name: windowName(window.WindowDurationMins), UsedPercent: window.UsedPercent, WindowMinutes: window.WindowDurationMins, ResetsAt: window.ResetsAt})
		}
	}
	if len(usage.Windows) == 0 {
		usage.Available = false
		usage.Note = "Codex reports no plan limits for this sign-in (an API key has none)."
	}
	return usage
}

// claudeLine is one limit as `claude -p /usage` prints it:
// "Current session: 72% used · resets Nov 21, 6:30am (UTC)".
var claudeLine = regexp.MustCompile(`^\s*(Current [^:]{1,60}):\s*(\d{1,3})% used(?:\s*·\s*resets\s+(.{1,60}))?\s*$`)

// claudeUsage has Claude Code print the plan's limits.
func claudeUsage(ctx context.Context) AgentUsage {
	binary, err := exec.LookPath("claude")
	if err != nil {
		return AgentUsage{Note: "Claude Code is not installed on this computer."}
	}
	directory, err := os.MkdirTemp("", "imrs-usage-")
	if err != nil {
		return AgentUsage{probeError: true, Note: "Could not ask Claude Code."}
	}
	defer os.RemoveAll(directory)
	cmd := exec.CommandContext(ctx, binary, "-p", "/usage")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = directory
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return AgentUsage{probeError: true, Note: "Claude Code did not answer /usage."}
	}
	return parseClaudeUsage(string(out), time.Now())
}

func parseClaudeUsage(text string, at time.Time) AgentUsage {
	usage := AgentUsage{Source: "claude /usage", AsOf: &at}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if match := claudeLine.FindStringSubmatch(line); match != nil {
			percent, _ := strconv.Atoi(match[2])
			usage.Windows = append(usage.Windows, UsageWindow{Name: match[1], UsedPercent: percent, Resets: strings.TrimSpace(match[3])})
			continue
		}
		if usage.Note == "" && strings.HasPrefix(line, "You are ") {
			usage.Note = limitWords(line)
		}
	}
	usage.Available = len(usage.Windows) > 0
	if !usage.Available && usage.Note == "" {
		usage.Note = "Claude Code did not report plan limits (an API key or another sign-in has none)."
	}
	return usage
}

func limitWords(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}
