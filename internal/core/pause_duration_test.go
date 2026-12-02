package core

import (
	"testing"
	"time"
)

func TestChangePauseDurationPreservesCountdown(t *testing.T) {
	for _, resting := range []bool{false, true} {
		t.Run(map[bool]string{false: "work", true: "rest"}[resting], func(t *testing.T) {
			e, now := testEngine(t)
			if resting {
				must(t, e.StartRest("manual"))
			} else {
				must(t, e.StartWork())
			}
			step(t, e, now, 5)
			e.Pause(0, false)
			remaining, previous := e.State.RemainingSeconds, *e.State.PreviousStatus
			e.PauseFor(1800, false)
			if e.State.PauseUntil == nil || *e.State.PauseUntil != now.Unix()+1800 {
				t.Fatal(e.State)
			}
			step(t, e, now, 10)
			e.PauseFor(3600, false)
			if e.State.PauseUntil == nil || *e.State.PauseUntil != now.Unix()+3600 {
				t.Fatal(e.State)
			}
			e.PauseFor(0, true)
			midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
			if e.State.PauseUntil == nil || *e.State.PauseUntil != midnight {
				t.Fatal(e.State)
			}
			e.PauseFor(0, false)
			if e.State.PauseUntil != nil || e.State.RemainingSeconds != remaining || *e.State.PreviousStatus != previous {
				t.Fatal(e.State)
			}
			e.PauseFor(30, false)
			step(t, e, now, 30)
			if e.State.Status != previous || e.State.RemainingSeconds != remaining {
				t.Fatal(e.State)
			}
		})
	}
}

func TestPauseForKeepsInactiveResumeGuard(t *testing.T) {
	e, now := testEngine(t)
	must(t, e.StartWork())
	e.PauseFor(0, false)
	must(t, e.SetInactive("locked", true))
	e.PauseFor(30, false)
	step(t, e, now, 30)
	if e.State.Status != "paused" {
		t.Fatal("resumed while locked", e.State)
	}
	must(t, e.SetInactive("locked", false))
	must(t, e.Tick())
	if e.State.Status != "working" {
		t.Fatal(e.State)
	}
}
