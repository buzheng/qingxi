package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestActiveScheduleBoundaries(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	for _, tc := range []struct {
		name         string
		start, end   int
		day, h, m, s int
		want         string
	}{
		{"before open", 9, 18, 4, 8, 59, 59, ""},
		{"at open", 9, 18, 4, 9, 0, 0, "2026-12-04"},
		{"before close", 9, 18, 4, 17, 59, 59, "2026-12-04"},
		{"at close", 9, 18, 4, 18, 0, 0, ""},
		{"unselected weekend", 9, 18, 5, 9, 0, 0, ""},
		{"overnight start", 22, 6, 4, 22, 0, 0, "2026-12-04"},
		{"overnight early Friday", 22, 6, 4, 0, 0, 0, ""},
		{"overnight midnight", 22, 6, 5, 0, 0, 0, "2026-12-04"},
		{"overnight last second", 22, 6, 5, 5, 59, 59, "2026-12-04"},
		{"overnight end", 22, 6, 5, 6, 0, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := ActiveSchedule{Enabled: true, Weekdays: [7]bool{4: true}, StartMinute: tc.start * 60, EndMinute: tc.end * 60}
			now := time.Date(2026, 12, tc.day, tc.h, tc.m, tc.s, 0, zone)
			week, err := s.compile()
			must(t, err)
			want := tc.want
			if want != "" {
				want += ":" + strconv.Itoa(s.StartMinute)
			}
			if got := week.window(now); got != want {
				t.Fatalf("window = %q, want %q", got, want)
			}
		})
	}
}

func TestActiveScheduleSettingsAndPreRest(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 3, 8, 59, 59, 0, n.Location())
	must(t, os.WriteFile(filepath.Join(e.Store.Dir, "settings.json"), []byte(`{"workMinutes": 5}`), 0600))
	reopened, err := Open(e.Store.Dir, e.Now, "en")
	must(t, err)
	s := reopened.Settings
	if !reflect.DeepEqual(s.ActiveSchedule, DefaultSettings().ActiveSchedule) || s.WorkMinutes != 5 {
		t.Fatal(s)
	}
	e = reopened
	s.ActiveSchedule.Enabled = true
	must(t, e.UpdateSettings(s))
	reopened, err = Open(e.Store.Dir, e.Now, "en")
	must(t, err)
	if !reflect.DeepEqual(reopened.Settings, s) {
		t.Fatal(reopened.Settings)
	}
	e = reopened
	must(t, e.StartWork())
	if e.State.Status != StatusOutsideSchedule || e.State.RoundEndAt != nil {
		t.Fatal(e.State)
	}
	step(t, e, n, 1)
	if e.State.Status != "working" || e.State.RemainingSeconds != 300 {
		t.Fatal(e.State)
	}
	step(t, e, n, 270)
	if e.Alert == nil || e.Alert.Kind != "pre-rest" || !e.CanPostponeRest() {
		t.Fatal(e.Alert)
	}
	s.ActiveSchedule.EndMinute = 9*60 + 5
	must(t, e.UpdateSettings(s))
	invalid := s
	invalid.ActiveSchedule.StartMinute = s.ActiveSchedule.EndMinute
	if err := e.UpdateSettings(invalid); err == nil || !reflect.DeepEqual(e.Settings, s) {
		t.Fatal("invalid settings replaced the active schedule")
	}
	step(t, e, n, 1)
	if e.Alert != nil || e.CanPostponeRest() {
		t.Fatal("warning or postponement survived an ineligible break")
	}
	step(t, e, n, 29)
	if e.State.Status != StatusOutsideSchedule || e.Summary(1).TotalCount != 0 {
		t.Fatal(e.State)
	}
	s.ActiveSchedule.Enabled = false
	must(t, e.UpdateSettings(s))
	step(t, e, n, 1)
	if e.State.Status != "working" || e.State.RemainingSeconds != 300 {
		t.Fatal(e.State)
	}
}

func TestScheduleExpiresRemindersAndRestartsProgress(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 3, 17, 58, 57, 0, n.Location())
	s := e.Settings
	s.ActiveSchedule.Enabled = true
	must(t, e.UpdateSettings(s))
	for _, title := range []string{"Water", "Blink", "Stretch"} {
		_, err := e.SaveReminder(Reminder{Title: title, IntervalMinutes: 1, Enabled: true, RequiresConfirmation: true})
		must(t, err)
	}
	long, err := e.SaveReminder(Reminder{Title: "Walk", IntervalMinutes: 2, Enabled: true})
	must(t, err)
	must(t, e.StartWork())
	step(t, e, n, 60)
	if e.Alert == nil || len(e.queue) != 2 {
		t.Fatalf("alert = %+v, queue = %v", e.Alert, e.queue)
	}
	snoozed := e.Alert.OccurrenceID
	must(t, e.SnoozeAlert(snoozed))
	step(t, e, n, 1)
	if e.Alert == nil || len(e.queue) != 1 || e.elapsed[long.ID] != 61 {
		t.Fatalf("alert = %+v, queue = %v, elapsed = %v", e.Alert, e.queue, e.elapsed)
	}
	shown, queued := e.Alert.OccurrenceID, e.queue[0]
	step(t, e, n, 2)
	if e.State.Status != StatusOutsideSchedule || e.Alert != nil || len(e.queue)+len(e.active)+len(e.snoozed) != 0 || e.elapsed[long.ID] != 0 {
		t.Fatal("inactive period retained alert or reminder progress")
	}
	var saved ReminderDay
	found, err := e.Store.Read("reminder-activity/2026-12-03.json", &saved, func() error { return nil })
	must(t, err)
	if !found || len(saved.Occurrences) != 3 {
		t.Fatal(saved)
	}
	for _, occurrence := range saved.Occurrences {
		if occurrence.Status != "expired" || occurrence.EndedAt == nil || *occurrence.EndedAt != n.Unix() {
			t.Fatal(occurrence)
		}
	}
	*n = time.Date(2026, 12, 4, 9, 0, 0, 0, n.Location())
	must(t, e.Tick())
	if e.State.RemainingSeconds != 3000 || e.Alert != nil {
		t.Fatal(e.State, e.Alert)
	}
	step(t, e, n, 59)
	if e.Alert != nil || len(e.active) != 0 {
		t.Fatal("reminder fired before one new minute elapsed")
	}
	step(t, e, n, 1)
	if e.Alert == nil || e.Alert.OccurrenceID == snoozed || e.Alert.OccurrenceID == shown || e.Alert.OccurrenceID == queued {
		t.Fatal(e.Alert)
	}
}

func TestScheduleKeepsActiveRestAndAllowsManualRest(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 3, 17, 54, 59, 0, n.Location())
	s := e.Settings
	s.ActiveSchedule.Enabled = true
	s.WorkMinutes, s.RestSeconds, s.RestPolicy = 5, 10, "forced"
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	step(t, e, n, 270)
	if e.Alert == nil || e.Alert.Kind != "pre-rest" || e.CanPostponeRest() {
		t.Fatal(e.Alert)
	}
	step(t, e, n, 31)
	if !e.HasRest() || e.State.RemainingSeconds != 9 {
		t.Fatal(e.State)
	}
	step(t, e, n, 9)
	if e.State.Status != StatusOutsideSchedule || e.Summary(1).CompletedCount != 1 {
		t.Fatal(e.State)
	}
	s.RestPolicy = "skippable"
	must(t, e.UpdateSettings(s))
	must(t, e.StartRest("manual"))
	if !e.HasRest() || e.CanPostponeActiveRest() {
		t.Fatal(e.State)
	}
	must(t, e.PostponeActiveRest())
	if !e.HasRest() {
		t.Fatal("postponed manual rest outside active hours")
	}
	step(t, e, n, 10)
	if summary := e.Summary(1); e.State.Status != StatusOutsideSchedule || summary.CompletedCount != 2 || summary.ManualCount != 1 || summary.ScheduledCount != 1 {
		t.Fatal(e.State, summary)
	}
}

func TestSchedulePauseAndSystemWake(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 3, 17, 59, 40, 0, n.Location())
	s := e.Settings
	s.ActiveSchedule.Enabled = true
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	step(t, e, n, 5)
	e.Pause(3600, false)
	until := *e.State.PauseUntil
	step(t, e, n, 15)
	if e.State.Status != "paused" || *e.State.PauseUntil != until || e.State.RemainingSeconds != 3000 {
		t.Fatal(e.State)
	}
	*n = time.Unix(until, 0).In(n.Location())
	must(t, e.Tick())
	if e.State.Status != StatusOutsideSchedule || e.State.PauseUntil != nil {
		t.Fatal(e.State)
	}
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("suspended", true))
	*n = time.Date(2026, 12, 4, 9, 0, 1, 0, n.Location())
	must(t, e.SetInactive("suspended", false))
	must(t, e.Tick())
	if e.State.Status != StatusOutsideSchedule {
		t.Fatal(e.State)
	}
	must(t, e.SetInactive("locked", false))
	if e.State.Status != "working" || e.State.RemainingSeconds != 3000 {
		t.Fatal(e.State)
	}
	e.Pause(0, false)
	*n = time.Date(2026, 12, 7, 9, 0, 1, 0, n.Location())
	must(t, e.Tick())
	if e.State.Status != "paused" {
		t.Fatal("indefinite pause was lifted by a new window")
	}
	s.WorkMinutes = 60
	must(t, e.UpdateSettings(s))
	e.Resume()
	if e.State.Status != "working" || e.State.RemainingSeconds != 3600 {
		t.Fatal(e.State)
	}
}

func TestScheduleWakeRetriesExpirationAfterStorageFailure(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 3, 17, 58, 0, 0, n.Location())
	s := e.Settings
	s.ActiveSchedule.Enabled = true
	must(t, e.UpdateSettings(s))
	_, err := e.SaveReminder(Reminder{Title: "Walk", IntervalMinutes: 1, Enabled: true})
	must(t, err)
	must(t, e.StartWork())
	step(t, e, n, 60)
	if e.Alert == nil {
		t.Fatal("no reminder to expire")
	}
	id := e.Alert.OccurrenceID
	must(t, e.SetInactive("suspended", true))
	*n = time.Date(2026, 12, 4, 9, 0, 0, 0, n.Location())
	profile := e.Store.Dir
	e.Store.Dir = filepath.Join(profile, "blocked")
	must(t, os.WriteFile(e.Store.Dir, nil, 0600))
	if err := e.SetInactive("suspended", false); err == nil || e.State.Status == "working" || e.Alert != nil {
		t.Fatal(err, e.State, e.Alert)
	}
	e.Store.Dir = profile
	must(t, e.Tick())
	if occurrence, _ := e.Occurrence(id); occurrence.Status != "expired" || e.State.Status != "working" || e.State.RemainingSeconds != 3000 {
		t.Fatal(occurrence, e.State)
	}
}

func TestSameDayPeriodsAndGap(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 12, 4, 11, 57, 0, 0, n.Location())
	s := e.Settings
	s.SmartPauseEnabled = true
	s.ActiveSchedule.Enabled = true
	s.ActiveSchedule.EndMinute = 12 * 60
	s.ActiveSchedule.AdditionalPeriods = []TimeRange{{13*60 + 30, 18 * 60}}
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	r, err := e.SaveReminder(Reminder{Title: "walk", Enabled: true, IntervalMinutes: 1})
	must(t, err)
	step(t, e, n, 60)
	id := e.Alert.OccurrenceID
	e.State.RoundEndAt = ptr(n.Unix() + 60)
	if e.CanPostponeRest() || e.inCurrentSchedule(*n, n.Add(2*time.Hour).Unix()) {
		t.Fatal("allowed crossing lunch")
	}
	_, err = e.TickWithIdle(2 * time.Minute)
	must(t, err)
	*n = n.Add(2 * time.Minute)
	must(t, e.Tick())
	if o, _ := e.Occurrence(id); o.Status != "expired" || e.State.Status != StatusOutsideSchedule || e.Alert != nil {
		t.Fatal(o, e.State)
	}
	*n = n.Add(90 * time.Minute)
	must(t, e.Tick())
	if e.State.Status != "working" || e.State.RemainingSeconds != 3000 || e.elapsed[r.ID] != 0 {
		t.Fatal(e.State)
	}
	// Crossing the gap in one tick must also start a fresh cycle.
	*n = n.AddDate(0, 0, 3).Add(-2 * time.Hour)
	must(t, e.StartWork())
	*n = n.Add(2 * time.Hour)
	must(t, e.Tick())
	if e.State.RemainingSeconds != 3000 || e.HasRest() {
		t.Fatal(e.State)
	}
}

func TestPeriodOverlapAndContinuity(t *testing.T) {
	s := ActiveSchedule{Enabled: true, Weekdays: [7]bool{0: true, 6: true}, StartMinute: 22 * 60, EndMinute: 6 * 60}
	sunday := time.Date(2026, 12, 6, 23, 0, 0, 0, time.Local)
	week, err := s.compile()
	must(t, err)
	if week.window(sunday) == "" || week.window(sunday) != week.window(sunday.Add(4*time.Hour)) {
		t.Fatal("lost Sunday overnight period")
	}
	for _, bad := range []TimeRange{{5 * 60, 8 * 60}, {23 * 60, 1 * 60}, {8 * 60, 8 * 60}, {-1, 10}, {12, 1440}} {
		s.AdditionalPeriods = []TimeRange{bad}
		if s.Validate() == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	s.AdditionalPeriods = []TimeRange{{9 * 60, 12 * 60}, {6 * 60, 9 * 60}}
	week, err = s.compile()
	must(t, err)
	if week.window(sunday) != week.window(sunday.Add(12*time.Hour)) || week.window(sunday.Add(13*time.Hour)) != "" {
		t.Fatal("adjacent periods should be continuous")
	}
	s.Weekdays[0] = false
	s.AdditionalPeriods = []TimeRange{{5 * 60, 8 * 60}}
	week, err = s.compile()
	must(t, err)
	if week.window(sunday.Add(8*time.Hour)) != "" {
		t.Fatal("unselected Monday used Sunday's daytime period")
	}
}

func TestLegacyAndAdditionalPeriods(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"activeSchedule":{"enabled":true,"startMinute":540,"endMinute":720,"weekdays":[true,true,true,true,true,false,false]}}`), 0600))
	e, err := Open(dir, time.Now, "en")
	must(t, err)
	s := e.Settings
	if s.SmartPauseEnabled || s.ActiveSchedule.NextPeriod() != (TimeRange{780, 900}) {
		t.Fatal(s)
	}
	s.ActiveSchedule.AdditionalPeriods = []TimeRange{{780, 1080}}
	must(t, e.UpdateSettings(s))
	s.ActiveSchedule.AdditionalPeriods[0].StartMinute = 600
	if e.UpdateSettings(s) == nil || e.Settings.ActiveSchedule.AdditionalPeriods[0].StartMinute != 780 {
		t.Fatal("edited invalid range changed saved state")
	}
	again, err := Open(dir, time.Now, "en")
	must(t, err)
	if !reflect.DeepEqual(again.Settings, e.Settings) {
		t.Fatal(again.Settings)
	}
}
