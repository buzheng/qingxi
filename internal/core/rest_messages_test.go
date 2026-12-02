package core

import (
	"slices"
	"testing"
)

func TestRestMessagesBySession(t *testing.T) {
	e, now := testEngine(t)
	if got := restMessageLines("  first  \r\n\n second\r\n \t"); !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("parsed lines: %q", got)
	}
	s := e.Settings
	s.RestMessages = "  first \r\n\n second \n"
	must(t, e.UpdateSettings(s))
	reopened, err := Open(e.Store.Dir, e.Now, "zh-CN")
	must(t, err)
	if reopened.Settings.RestMessages != s.RestMessages {
		t.Fatal("messages did not persist")
	}
	must(t, e.StartRest("manual"))
	selected := e.RestMessage()
	if selected != "first" && selected != "second" {
		t.Fatalf("unexpected selection %q", selected)
	}
	step(t, e, now, 2)
	if e.RestMessage() != selected {
		t.Fatal("message changed during the break")
	}
	e.Pause(0, false)
	if e.RestMessage() != selected {
		t.Fatal("message changed while paused")
	}
	e.Resume()
	if e.RestMessage() != selected {
		t.Fatal("message changed on resume")
	}
	must(t, e.EndRest(false))
	s.RestMessages = " next session "
	s.WorkMinutes = 5
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	step(t, e, now, 300)
	if !e.HasRest() {
		t.Fatal("scheduled rest did not start")
	}
	if e.RestMessage() != "next session" {
		t.Fatalf("new session: %q", e.RestMessage())
	}
	must(t, e.EndRest(false))
	s.RestMessages = " \n\r\n "
	must(t, e.UpdateSettings(s))
	must(t, e.StartRest("manual"))
	if e.RestMessage() != e.Messages().RestMessage() {
		t.Fatal("empty messages did not use localized default")
	}
	s.Language = "en"
	must(t, e.UpdateSettings(s))
	if e.RestMessage() != "Step away and take a break." {
		t.Fatalf("default did not follow language: %q", e.RestMessage())
	}
}
