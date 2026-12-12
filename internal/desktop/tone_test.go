package desktop

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

func TestEndToneOnlyAfterSavedCompletion(t *testing.T) {
	a := testApp(t)
	e := a.Engine
	now := e.Now()
	e.Now = func() time.Time { return now }
	played := 0
	a.playEndTone = func() *audio.Player { played++; return nil }
	s := e.Settings
	s.SmartPauseEnabled = true
	s.RestSeconds = 10
	a.changeSettings(s)
	must(t, a.flushSettings())
	must(t, e.StartRest("manual"))
	now = now.Add(10 * time.Second)
	dir := e.Store.Dir
	e.Store.Dir = filepath.Join(dir, "blocked")
	must(t, os.WriteFile(e.Store.Dir, nil, 0600))
	if a.tick(3*time.Minute) == nil || played != 0 {
		t.Fatal("played on storage error")
	}
	e.Store.Dir = dir
	must(t, a.tick(3*time.Minute))
	must(t, a.tick(0))
	if played != 1 || e.Summary(1).CompletedCount != 1 {
		t.Fatal(played, e.State)
	}
	must(t, e.StartRest("manual"))
	must(t, e.EndRest(false))
	must(t, e.StartRest("manual"))
	must(t, e.PostponeActiveRest())
	must(t, e.StartRest("manual"))
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("locked", false))
	must(t, a.tick(0))
	if played != 1 {
		t.Fatal("an interrupted break played a tone")
	}
	s.RestPolicy = "forced"
	a.changeSettings(s)
	must(t, a.flushSettings())
	must(t, e.StartRest("manual"))
	must(t, e.EndRest(true))
	now = now.Add(50 * time.Minute)
	must(t, a.tick(0))
	if !e.HasRest() || played != 1 {
		t.Fatal("scheduled break did not start silently")
	}
	now = now.Add(10 * time.Second)
	must(t, a.tick(0))
	if played != 2 {
		t.Fatal("strict scheduled break did not chime")
	}
	s.SoundEnabled = false
	a.changeSettings(s)
	must(t, a.flushSettings())
	must(t, e.StartRest("manual"))
	now = now.Add(10 * time.Second)
	must(t, a.tick(0))
	if played != 2 || e.HasRest() {
		t.Fatal("mute was ignored")
	}
}
