package app

import (
	"runtime"
	"strings"
	"testing"
)

const koreanReply = "## 확인 결과\n**이번 주 일정**을 모두 정리했습니다. 월요일에는 기획 회의가 있고, 수요일 오후에는 디자인 검토가 예정되어 있습니다.\n\n금요일에는 [공유 문서](https://example.org/notes)에서 최종 내용을 확인하고, `완료` 버튼을 눌러 주세요. 변경 사항은 팀원들에게도 자동으로 전달됩니다."

func TestBubblePlainReply(t *testing.T) {
	for raw, want := range map[string]string{
		"## 제목\r\n**굵게** *강조* `코드`":               "제목\n굵게 강조 코드",
		"[공유 문서](https://example.org/a_(b)) 및 C#": "공유 문서 및 C#",
		"* 첫 항목\n* 다음 항목":                         "• 첫 항목\n• 다음 항목",
	} {
		if got := plainReply(raw); got != want {
			t.Errorf("%q => %q", raw, got)
		}
	}
}

func TestBubbleTextFit(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, dpi := range []int{96, 120, 144, 192} {
		b := &bubbleBoard{view: &appView{}, dpi: dpi, stacks: make(map[string][]*bubble)}
		b.state(true, false)
		b.reply("stream", "**일정", true)
		b.reply("stream", "** 확인", true)
		stack := b.stacks["right-center"]
		m := stack[0]
		if m.plain != "일정 확인" {
			t.Fatal(m.plain)
		}
		work := winRect{Left: -9000, Top: -6000, Right: -9000 + int32(1680*dpi/96), Bottom: -6000 + int32(960*dpi/96)}
		for _, raw := range []string{koreanReply, strings.Repeat(koreanReply+"\n", 6), strings.Repeat("W", 400), strings.Repeat("한글\n", 80), strings.Repeat("i", 300)} {
			b.reply("stream", raw, false)
			b.layout("right-center", stack, work)
			o := m.window
			if raw == koreanReply && (o.text != plainReply(raw) || o.surface.height <= 122*dpi/96) {
				t.Fatalf("dpi=%d: %dx%d %q", dpi, o.surface.width, o.surface.height, o.text)
			}
			if len([]rune(raw)) > 300 && !strings.HasSuffix(o.text, "…") {
				t.Fatal("missing ellipsis", dpi, o.text)
			}
			if m.bounds.Right != work.Right-int32(16*dpi/96) || o.surface.height > int(work.Bottom-work.Top)*2/5 {
				t.Fatal("bad bounds", m.bounds)
			}
			r := winRect{Right: int32(o.surface.width) - 2*int32(o.px(14))}
			o.drawText(o.surface.dc, &r, 0x400)
			if int(r.Bottom)+2*int(o.px(11)) > o.surface.height || int(r.Right)+2*int(o.px(14)) > o.surface.width {
				t.Fatal("partial line", dpi, r, o.surface.height)
			}
		}
		b.close()
	}
}
