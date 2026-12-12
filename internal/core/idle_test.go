package core

import (
	"testing"
	"time"
)

func TestSmartPauseThresholdAndReturn(t *testing.T) {
	for _, tc := range []struct {
		rest, away int
		remaining  int64
	}{{300, 180, 2880}, {300, 299, 2880}, {300, 300, 3000}, {300, 600, 3000}, {30, 120, 3000}} {
		e, now := testEngine(t)
		s := e.Settings
		s.RestSeconds = tc.rest
		s.SmartPauseEnabled = true
		must(t, e.UpdateSettings(s))
		must(t, e.StartWork())
		start := *now
		tick := func(at, idle int) {
			*now = start.Add(time.Duration(at) * time.Second)
			completed, err := e.TickWithIdle(time.Duration(idle) * time.Second)
			must(t, err)
			if completed {
				t.Fatal("idle counted as a completed break")
			}
		}
		tick(119, 119)
		if e.State.Status != "working" || e.State.RemainingSeconds != 2881 {
			t.Fatal(e.State)
		}
		tick(120, 120)
		tick(tc.away, tc.away)
		if e.State.Status != StatusIdle || e.State.RemainingSeconds != 2880 || e.State.RoundEndAt != nil {
			t.Fatal(e.State)
		}
		tick(tc.away+1, 1)
		if e.State.Status != "working" || e.State.RemainingSeconds != tc.remaining || e.Summary(7).TotalCount != 0 {
			t.Fatalf("rest=%d away=%d: %+v", tc.rest, tc.away, e.State)
		}
	}
}

func TestSmartPauseRespectsUserAndPowerState(t *testing.T) {
	e, now := testEngine(t)
	tick := func(idle time.Duration) { _, err := e.TickWithIdle(idle); must(t, err) }
	must(t, e.StartWork())
	tick(3 * time.Minute)
	if e.State.Status != "working" {
		t.Fatal("smart pause defaulted on")
	}
	s := e.Settings
	s.SmartPauseEnabled = true
	must(t, e.UpdateSettings(s))
	tick(3 * time.Minute)
	e.PauseFor(0, false)
	tick(0)
	if e.State.Status != "paused" {
		t.Fatal("idle lifted manual pause")
	}
	e.Resume()
	tick(3 * time.Minute)
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("suspended", true))
	must(t, e.SetInactive("locked", false))
	tick(0)
	if e.State.Status != "stopped" {
		t.Fatal(e.State)
	}
	must(t, e.SetInactive("suspended", false))
	if e.State.Status != "working" {
		t.Fatal(e.State)
	}
	*now = now.Add(3 * time.Minute)
	tick(3 * time.Minute)
	s.SmartPauseEnabled = false
	must(t, e.UpdateSettings(s))
	if e.State.Status != "working" || e.State.RemainingSeconds != 2820 {
		t.Fatal(e.State)
	}
	e.Pause(60, false)
	s.SmartPauseEnabled = true
	must(t, e.UpdateSettings(s))
	tick(4 * time.Minute)
	if e.State.Status != "paused" || e.State.PauseUntil == nil {
		t.Fatal(e.State)
	}
}

func TestSmartPauseFreezesReminders(t *testing.T) {
	e, now := testEngine(t)
	s := e.Settings
	s.SmartPauseEnabled = true
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	r, err := e.SaveReminder(Reminder{Title: "Water", Enabled: true, IntervalMinutes: 1, RequiresConfirmation: true})
	must(t, err)
	step(t, e, now, 60)
	id := e.Alert.OccurrenceID
	*now = now.Add(15 * time.Second)
	_, err = e.TickWithIdle(2 * time.Minute)
	must(t, err)
	if o, _ := e.Occurrence(id); o.Status != "expired" || e.Alert != nil {
		t.Fatal(o)
	}
	e.elapsed[r.ID] = 59
	*now = now.Add(5 * time.Minute)
	_, err = e.TickWithIdle(7 * time.Minute)
	must(t, err)
	must(t, e.Tick())
	if e.elapsed[r.ID] != 59 || e.Alert != nil {
		t.Fatal("idle advanced reminders")
	}
	step(t, e, now, 1)
	if e.Alert == nil || e.Alert.OccurrenceID == id {
		t.Fatal("reminder did not resume")
	}
	must(t, e.DismissVisibleAlert())
	e.State.RoundEndAt = ptr(now.Unix() + 30)
	must(t, e.Tick())
	if e.Alert == nil || e.Alert.Kind != "pre-rest" {
		t.Fatal(e.Alert)
	}
	_, err = e.TickWithIdle(2 * time.Minute)
	must(t, err)
	if e.Alert != nil || e.State.Status != StatusIdle {
		t.Fatal(e.Alert, e.State)
	}
}
