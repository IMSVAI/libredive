package macdesk

import "testing"

func TestFrontmost(t *testing.T) {
	app, err := Frontmost()
	if err != nil {
		t.Skip(err) // no window server session
	}
	if app.PID <= 0 {
		t.Fatal(app)
	}
	t.Logf("frontmost %+v", app)
	if Activate(-1) || Activate(int32(1<<30)) {
		t.Fatal("activated a missing app")
	}
}
