package desktop

import (
	"sort"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
)

// Some providers use a truncated first user turn as the session title.
func chatTitle(title string) string {
	if strings.HasPrefix(strings.TrimSpace(title), "You have just been started. No messages are waiting.") {
		return ""
	}
	return title
}

// A new chat exists before the provider writes a transcript. Preserve its
// live identity and state when the provider eventually lists it.
func mergeChats(live []app.Instance, saved []paddock.Session, channels map[string]bool) []app.Instance {
	out := make([]app.Instance, 0, len(live)+len(saved))
	byID := map[string]int{}
	for _, r := range live {
		k := r.Image + "/" + r.SessionID
		if r.SessionID == "" {
			k = "name:" + r.Name
		}
		if _, ok := byID[k]; ok || channels[k] {
			continue
		}
		byID[k] = len(out)
		out = append(out, r)
	}
	for _, s := range saved {
		s.Title = chatTitle(s.Title)
		k := s.Image + "/" + s.SessionID
		if s.SessionID == "" || channels[k] {
			continue
		}
		if idx, ok := byID[k]; ok {
			r := &out[idx]
			if (r.Title == "" || r.Title == r.Image) && s.Title != "" {
				r.Title = s.Title
			}
			if later(s.UpdatedAt, r.UpdatedAt) {
				r.UpdatedAt = s.UpdatedAt
			}
			continue
		}
		if s.LoadSession != nil && !*s.LoadSession {
			continue
		}
		byID[k] = len(out)
		out = append(out, app.Instance{Image: s.Image, Bot: s.Image, SessionID: s.SessionID, CWD: s.CWD, Title: s.Title, UpdatedAt: s.UpdatedAt, State: "stopped"})
	}
	sort.SliceStable(out, func(i, j int) bool { return later(out[i].UpdatedAt, out[j].UpdatedAt) })
	return out
}
func later(a, b string) bool {
	x, _ := time.Parse(time.RFC3339Nano, a)
	y, _ := time.Parse(time.RFC3339Nano, b)
	return x.After(y)
}
