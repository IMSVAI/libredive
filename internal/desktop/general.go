package desktop

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/IMSVAI/libredive/internal/app"
	"golang.org/x/sys/windows"
)

var generalName = "channel-" + base64.RawURLEncoding.EncodeToString([]byte("general"))

// Trimmed from imrs-base/internal/crew/prompt.go and channelOnboardingSection
// in agentsmd.go. Only the initial wake has naming instructions.
func wakeLanguage(lang uintptr) string {
	if lang&0x3ff == 0x12 {
		return "Korean"
	}
	return "English"
}

func chatWake(lang uintptr) string {
	return "You have just been started. No messages are waiting. The text you write in this turn is the first thing the operator sees. Write in " + wakeLanguage(lang) + ". In one or two short sentences, greet the operator and explain that pressing the microphone button below the input starts voice conversation mode, making it easy to control the computer. Do not use tools or take any actions."
}

func firstWake(lang uintptr) string {
	language := wakeLanguage(lang)
	return "You have just been started. No messages are waiting. Read AGENTS.md in your working directory. The text you write in this turn is the first thing the operator sees. Write in " + language + ". Greet the operator in one or two lines and identify this channel as #general. Introduce yourself as their personal assistant and ask what they would like to call you. Wait for their answer. Treat your id as an internal identifier. Do not suggest or invent a name."
}

// EnsureGeneral runs before the app writes onboarding.complete. The saved
// channel covers concurrent requests and retries before that marker exists.
// After setup the marker also protects an intentional channel deletion.
func (b *Backend) EnsureGeneral(ctx context.Context, preferred string) (app.Instance, error) {
	b.lifecycle.Lock()
	defer b.lifecycle.Unlock()
	if r, ok := b.room(generalName); ok {
		return r, nil
	}
	done, err := os.ReadFile(filepath.Join(b.StateDir(), "onboarding.complete"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return app.Instance{}, err
	}
	if string(done) == "done\n" {
		return app.Instance{}, nil
	}
	ready := b.ReadyAgents()
	if len(ready) == 0 {
		return app.Instance{}, errors.New("no managed agent is ready")
	}
	if !slices.Contains(ready, preferred) {
		preferred = ready[0]
	}
	r, err := b.create(ctx, "create", app.Request{Channel: true, Name: "general", Image: preferred})
	if err != nil {
		return app.Instance{}, err
	}
	return b.greet(ctx, r, firstWake)
}

func (b *Backend) greet(ctx context.Context, r app.Instance, prompt func(uintptr) string) (app.Instance, error) {
	lang, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	s, err := b.client.Turn(ctx, r.Name, []object{{"type": "text", "text": prompt(lang)}}, false)
	if err != nil {
		return r, err
	}
	r.State = state(s.Turn)
	return b.remember(r), nil
}
