package app

import (
	"encoding/json"
	"image"
	"log"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

// overlays is the macOS counterpart of the Windows overlays: the agent's
// pointer, Interface reply bubbles and the voice-mode badge with its ×
// stop and approval card. The page reports voice state through the
// "voice", "voiceReply" and "voiceApproval" bridge messages; the backend
// reports the agent pointer and replies. It returns the cleanup.
func (v *macView) overlays(start string, b Backend) func() {
	if err := initPanels(); err != nil {
		log.Printf("overlays unavailable: %v", err)
		return func() {}
	}
	_, token, _ := strings.Cut(start, "#")
	board := newMacBoard(v)

	const arrow = 32
	art := image.NewRGBA(image.Rect(0, 0, 2*arrow, 2*arrow))
	drawAgentArrow(art)
	cursor := imagePanel(art, arrow)
	source, hasCursor := b.(interface{ SetCursorHandler(func(int, int, bool)) })
	if hasCursor {
		source.SetCursorHandler(func(x, y int, _ bool) {
			v.dispatch(func() {
				if cursor.win == 0 {
					return
				}
				// overlay.Event.Physical is CG points from the top left.
				p := fromCG(float64(x), float64(y))
				board.hover.agent = p
				board.hover.agentUntil = time.Now().Add(300 * time.Millisecond)
				if board.hover.target != nil {
					board.poll()
				}
				hot := cursorHotspot(arrow)
				cursor.showAt(nsRect{nsPoint{p.X - float64(hot.X), p.Y + float64(hot.Y) - arrow}, nsSize{arrow, arrow}})
			})
		})
	}
	replies, hasReplies := b.(interface {
		SetInterfaceReplyHandler(func(string, string, string, bool))
	})
	if hasReplies {
		replies.SetInterfaceReplyHandler(board.interfaceReply)
	}

	hidden := false
	restore := func() {
		if hidden {
			hidden = false
			v.window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
			cls("NSApplication").Send(sel("sharedApplication")).Send(sel("activateIgnoringOtherApps:"), true)
		}
	}
	approval := newMacApproval(func(key, option string) {
		data, _ := json.Marshal(map[string]any{"key": key, "optionId": option})
		v.eval("window.dispatchEvent(new CustomEvent('voice-answer',{detail:" + string(data) + "}))")
	})
	var voice *macVoice
	voice = newMacVoice(func() {
		approval.hide()
		board.state(false, false)
		v.eval("window.dispatchEvent(new Event('voice-stop'))")
		voice.hide()
		restore()
	})
	// Bridge messages arrive on the main thread (WKScriptMessageHandler).
	v.bindings["voiceReply"] = func(value string) {
		key, data, found := strings.Cut(value, "|")
		var r struct {
			ID, Text string
			Delta    bool
		}
		if !found || key != token || token == "" || json.Unmarshal([]byte(data), &r) != nil {
			return
		}
		board.reply(r.ID, r.Text, r.Delta)
	}
	v.bindings["voice"] = func(value string) {
		key, data, found := strings.Cut(value, "|")
		var state voiceState
		if !found || key != token || token == "" || json.Unmarshal([]byte(data), &state) != nil {
			return
		}
		if (state.Status != "listening" && state.Status != "preparing") || !voice.show(state) {
			approval.hide()
			board.state(false, false)
			voice.hide()
			restore()
			return
		}
		board.voice(state)
		if !hidden {
			hidden = true
			v.window.Send(sel("orderOut:"), objc.ID(0))
		}
	}
	v.bindings["voiceApproval"] = func(value string) {
		key, data, ok := strings.Cut(value, "|")
		var p approvalPrompt
		if !ok || token == "" || key != token || json.Unmarshal([]byte(data), &p) != nil {
			return
		}
		if board.enabled.Load() {
			approval.show(p)
		} else {
			approval.hide()
		}
	}
	return func() {
		if hasCursor {
			source.SetCursorHandler(nil)
		}
		if hasReplies {
			replies.SetInterfaceReplyHandler(nil)
		}
		approval.destroy()
		board.close()
		cursor.destroy()
		voice.destroy()
	}
}
