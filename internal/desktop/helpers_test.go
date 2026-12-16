package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMSVAI/libredive/internal/paddock"
)

type fakeHelper struct {
	opened     []string
	configured []string
	stopped    int
	prompts    [][]object
}

func (f *fakeHelper) Open(_ context.Context, name, image, dir, session string) (paddock.Instance, error) {
	f.opened = append(f.opened, session)
	return paddock.Instance{Name: name, Image: image, SessionID: "session", ConfigOptions: json.RawMessage(`[{"id":"model"}]`)}, nil
}
func (f *fakeHelper) State(context.Context, string) (paddock.Snapshot, error) {
	return paddock.Snapshot{LastSequence: 7}, nil
}
func (f *fakeHelper) Stop(context.Context, string) error { f.stopped++; return nil }
func (f *fakeHelper) Config(_ context.Context, name, id string, value any) (paddock.Snapshot, error) {
	f.configured = append(f.configured, id+"="+value.(string))
	return paddock.Snapshot{ConfigOptions: json.RawMessage(`[{"id":"reasoning_effort"}]`)}, nil
}
func (f *fakeHelper) Turn(_ context.Context, name string, prompt any, interrupt bool) (paddock.Snapshot, error) {
	f.prompts = append(f.prompts, prompt.([]object))
	return paddock.Snapshot{}, nil
}
func (f *fakeHelper) Events(ctx context.Context, name string, since int64, follow bool, emit func(paddock.Event) error) error {
	if since != 7 || !follow {
		return errors.New("bad cursor")
	}
	for _, p := range []string{`{"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"text":"done"}}}}`, `{"method":"paddock/turn","params":{"state":"completed"}}`} {
		if err := emit(paddock.Event{Payload: json.RawMessage(p)}); err != nil {
			return err
		}
	}
	return nil
}

type fakeDevice struct {
	shots, clicks int
	fail          bool
}

func (d *fakeDevice) Close() {}
func (d *fakeDevice) Call(name string, a object) ([]object, error) {
	switch name {
	case "screenshot":
		d.shots++
		if d.fail {
			return nil, errors.New("capture failed")
		}
		return []object{{}, {"type": "image", "mimeType": "image/jpeg", "data": fmt.Sprint(d.shots)}}, nil
	case "click":
		d.clicks++
		return []object{{"text": "clicked"}}, nil
	}
	return nil, errors.New("unexpected tool")
}
func testHelper(t *testing.T) (*lane, *fakeHelper, *fakeDevice) {
	t.Helper()
	f := new(fakeHelper)
	d := new(fakeDevice)
	ctx, cancel := context.WithCancel(context.Background())
	h := &helpers{ctx: ctx, cancel: cancel, client: f, current: func(chat string) string { return chat + "/live" }, newDevice: func() device { return d }}
	dir := t.TempDir()
	l := &lane{h: h, role: "interface", dir: filepath.Join(dir, "interface"), file: filepath.Join(dir, "interface.json"), wake: make(chan struct{}, 1)}
	if err := l.load(); err != nil {
		t.Fatal(err)
	}
	h.roles = map[string]*lane{"interface": l}
	t.Cleanup(func() { cancel(); h.wg.Wait() })
	return l, f, d
}
func (l *lane) post(body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	l.settings(w, httptest.NewRequest("POST", "/api/settings/interface", strings.NewReader(body)))
	return w
}
func TestHelperSettings(t *testing.T) {
	l, f, _ := testHelper(t)
	if l.cfg.Mode != "off" || assistantGuide("") != guide {
		t.Fatal("not off by default")
	}
	if _, err := l.h.dispatch("a", "ask_interface", object{"message": "a", "context": "keep"}); err == nil {
		t.Fatal("disabled tool")
	}
	if w := l.post(`{"mode":"api","baseUrl":"http://example.com","apiModel":"a","apiKey":"private"}`); w.Code != 400 {
		t.Fatal(w)
	}
	if w := l.post(`{"mode":"api","baseUrl":"https://example.com/v1","apiModel":"a","apiKey":"private"}`); w.Code != 200 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w)
	}
	data, err := os.ReadFile(l.file)
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal("key storage")
	}
	if w := l.post(`{"mode":"off","baseUrl":"https://example.com/v1"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"configured":true`) {
		t.Fatal(w)
	}
	if _, err := os.Stat(l.dir); !os.IsNotExist(err) {
		t.Fatal("created helper home while off")
	}
	if w := l.post(`{"mode":"api","baseUrl":"https://different.example","apiModel":"a"}`); w.Code != 400 {
		t.Fatal("key reused on another host")
	}
	if w := l.post(`{"mode":"harness","image":"codex","clearKey":true,"model":"luna","effort":"low"}`); w.Code != 200 || len(l.cfg.Key) != 0 {
		t.Fatal(w)
	}
	if strings.Join(f.configured, ",") != "model=luna,reasoning_effort=low" {
		t.Fatal(f.configured)
	}
	if w := l.post(`{"mode":"off","image":"codex"}`); w.Code != 200 || f.stopped != 1 {
		t.Fatal(w)
	}
	if w := l.post(`{"mode":"harness","image":"codex"}`); w.Code != 200 || f.opened[1] != "session" {
		t.Fatal("did not resume")
	}
}
func TestAdvisorRouting(t *testing.T) {
	l, f, d := testHelper(t)
	l.role = "advisor"
	l.h.roles = map[string]*lane{"advisor": l}
	l.cfg.roleFields = roleFields{Mode: "harness", Image: "claude"}
	r, err := l.h.dispatch("a", "ask_advisor", object{"message": "plan"})
	if err != nil {
		t.Fatal(err)
	}
	j := l.jobs[0]
	j.state = "running"
	if _, err = l.run(context.Background(), j); err != nil || d.shots != 0 || len(f.prompts[0]) != 1 {
		t.Fatal("advisor received screen", err)
	}
	send := func(id any) error {
		_, err := l.h.dispatch(l.name(), "send_to_main", object{"requestId": id, "message": "answer"})
		return err
	}
	if send("wrong") == nil || send(r["requestId"]) != nil || send(j.id) == nil || j.reply != "answer" {
		t.Fatal("invalid or duplicate reply accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j.cancel = cancel
	l.h.cancelChat("other")
	if ctx.Err() != nil {
		t.Fatal("wrong chat cancelled")
	}
	l.h.cancelChat("a")
	if ctx.Err() == nil || j.state != "cancelled" {
		t.Fatal("request still running")
	}
}
func TestHelperFIFO(t *testing.T) {
	l, f, d := testHelper(t)
	l.cfg.roleFields = roleFields{Mode: "harness", Image: "codex"}
	var bubbles []string
	l.h.bubble = func(chat, id, text string, delta bool) {
		if !delta || !strings.HasPrefix(id, "interface-") {
			t.Error("wrong bubble id or delta")
		}
		bubbles = append(bubbles, chat+":"+text)
	}
	results := make(chan string, 2)
	l.h.deliver = func(ctx context.Context, j *job, text string) error { results <- j.chat + " " + text; return nil }
	for i, chat := range []string{"first", "second"} {
		r, err := l.h.dispatch(chat, "ask_interface", object{"message": "work", "context": []string{"keep", "fresh"}[i]})
		if err != nil || r["position"] != i+1 || r["queueLength"] != i+1 {
			t.Fatal(r, err)
		}
		q := object{"requestId": r["requestId"]}
		if _, err = l.h.dispatch("other", "request_status", q); err == nil {
			t.Fatal("foreign request")
		}
		if _, err = l.h.dispatch(chat, "request_status", q); err != nil {
			t.Fatal(err)
		}
	}
	if w := l.post(`{"mode":"off"}`); w.Code != 409 {
		t.Fatal(w)
	}
	if d.shots != 0 {
		t.Fatal("captured before dequeue")
	}
	l.h.wg.Add(1)
	go l.loop()
	for _, chat := range []string{"first", "second"} {
		select {
		case got := <-results:
			if !strings.HasPrefix(got, chat+" ") || !strings.Contains(got, "chatId="+chat) || !strings.HasSuffix(got, "done") {
				t.Fatal(got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out")
		}
	}
	l.h.cancel()
	l.h.wg.Wait()
	if strings.Join(bubbles, ",") != "first:done,second:done" {
		t.Fatal(bubbles)
	}
	if len(f.opened) != 2 || f.opened[1] != "" || len(f.prompts) != 2 || f.prompts[0][1]["data"] != "1" || f.prompts[1][1]["data"] != "2" {
		t.Fatal(f)
	}
}
func TestHelperAPI(t *testing.T) {
	l, _, d := testHelper(t)
	var bubble string
	l.h.bubble = func(chat, id, text string, delta bool) {
		if chat == "a" && id == "interface-id" && !delta {
			bubble = text
		}
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Messages []object
			Tools    []object
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Tools) != 10 || r.URL.Path != "/v1/chat/completions" {
			t.Error("invalid request")
		}
		if calls == 1 {
			raw, _ := json.Marshal(req.Messages)
			if !strings.Contains(string(raw), "data:image/jpeg;base64,1") {
				t.Error("missing image")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"working","tool_calls":[{"id":"c","type":"function","function":{"name":"click","arguments":"{\"x\":1,\"y\":2}"}}]}}]}`)
		} else {
			if req.Messages[3]["tool_call_id"] != "c" {
				t.Error("missing tool result")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"d","type":"function","function":{"name":"send_to_main","arguments":"{\"requestId\":\"id\",\"message\":\"ok\"}"}}]}}]}`)
		}
	}))
	defer server.Close()
	raw, _ := json.Marshal(roleFields{Mode: "api", BaseURL: server.URL + "/v1", APIModel: "test"})
	if w := l.post(string(raw)); w.Code != 200 {
		t.Fatal(w)
	}
	j := &job{id: "id", chat: "a", session: "a/live", message: "click", fresh: true}
	l.history = []object{{"role": "user", "content": "old"}}
	got, err := l.run(context.Background(), j)
	if err != nil || got != "ok" || bubble != "working" || d.clicks != 1 || len(l.history) != 2 {
		t.Fatal(got, err)
	}
	d.fail = true
	if _, err = l.run(context.Background(), j); err == nil || calls != 2 {
		t.Fatal("continued without screenshot")
	}
}
