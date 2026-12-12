package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestUnsupportedSchemaDoesNotOverwriteData(t *testing.T) {
	dir := t.TempDir()
	original := []byte(`{"schemaVersion":2,"reminders":[]}`)
	must(t, os.WriteFile(filepath.Join(dir, "reminders.json"), original, 0600))
	_, err := Open(dir, time.Now, "en")
	if !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("expected unsupported schema, got %v", err)
	}
	actual, err := os.ReadFile(filepath.Join(dir, "reminders.json"))
	must(t, err)
	if string(actual) != string(original) {
		t.Fatal("unsupported data changed")
	}
}

func TestRetentionAndActivityBackupRecovery(t *testing.T) {
	e, n := testEngine(t)
	key := n.Format("2006-01-02")
	day := RestDay{SchemaVersion: 1, Date: key, Sessions: []RestSession{{ID: "saved", Source: "manual", PlannedSeconds: 60, ActiveSeconds: 30, Outcome: "completed"}}}
	must(t, e.Store.Write("rest-activity/"+key+".json", day))
	must(t, e.Store.Write("rest-activity/"+key+".json", day))
	must(t, os.WriteFile(filepath.Join(e.Store.Dir, "rest-activity", key+".json"), []byte("broken"), 0600))
	oldKey := n.AddDate(0, 0, -90).Format("2006-01-02")
	must(t, e.Store.Write("rest-activity/"+oldKey+".json", RestDay{SchemaVersion: 1, Date: oldKey, Sessions: []RestSession{}}))
	again, err := Open(e.Store.Dir, e.Now, "en")
	must(t, err)
	if again.Summary(1).CompletedCount != 1 {
		t.Fatal("backup not recovered")
	}
	if _, err = os.Stat(filepath.Join(e.Store.Dir, "rest-activity", oldKey+".json")); !os.IsNotExist(err) {
		t.Fatal("old activity not removed")
	}
}

func testEngine(t *testing.T) (*Engine, *time.Time) {
	t.Helper()
	n := time.Date(2026, 10, 25, 23, 50, 0, 0, time.FixedZone("CST", 8*3600))
	dir := t.TempDir()
	e, err := Open(dir, func() time.Time { return n }, "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	return e, &n
}
func step(t *testing.T, e *Engine, n *time.Time, seconds int) {
	t.Helper()
	for range seconds {
		*n = n.Add(time.Second)
		if err := e.Tick(); err != nil {
			t.Fatal(err)
		}
	}
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestWorkRestAndPauseDeadlines(t *testing.T) {
	e, n := testEngine(t)
	s := e.Settings
	s.WorkMinutes = 5
	s.RestSeconds = 10
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	step(t, e, n, 270)
	if e.Alert == nil || e.Alert.Kind != "pre-rest" {
		t.Fatal("pre-rest reminder missing")
	}
	step(t, e, n, 5)
	if e.Alert != nil {
		t.Fatal("pre-rest alert did not hide")
	}
	e.Pause(30, false)
	remaining := e.State.RemainingSeconds
	step(t, e, n, 29)
	if e.State.Status != "paused" {
		t.Fatal("resumed early")
	}
	step(t, e, n, 1)
	if e.State.Status != "working" || e.State.RemainingSeconds != remaining {
		t.Fatal(e.State)
	}
	step(t, e, n, int(remaining))
	if e.State.Status != "resting" {
		t.Fatal(e.State)
	}
	step(t, e, n, 10)
	if e.State.Status != "working" {
		t.Fatal(e.State)
	}
	summary := e.Summary(1)
	if summary.CompletedCount != 1 || summary.RestSeconds != 10 {
		t.Fatal(summary)
	}
}
func TestPostponeRest(t *testing.T) {
	e, n := testEngine(t)
	s := e.Settings
	s.WorkMinutes = 5
	must(t, e.UpdateSettings(s))
	must(t, e.StartWork())
	step(t, e, n, 270)
	end := *e.State.RoundEndAt
	e.PostponeRest()
	if *e.State.RoundEndAt != end+300 || e.State.RemainingSeconds != 330 || e.Alert != nil {
		t.Fatal("postpone did not extend the current break deadline", e.State)
	}
	step(t, e, n, 300)
	if e.State.Status != "working" || e.Alert == nil || e.Alert.Kind != "pre-rest" {
		t.Fatal("pre-rest reminder did not repeat", e.State)
	}
	step(t, e, n, 30)
	if e.State.Status != "resting" {
		t.Fatal("postponed break did not start", e.State)
	}
}
func TestPostponeActiveRest(t *testing.T) {
	for _, paused := range []bool{false, true} {
		t.Run(map[bool]string{false: "active", true: "paused"}[paused], func(t *testing.T) {
			e, n := testEngine(t)
			must(t, e.StartRest("manual"))
			step(t, e, n, 4)
			if paused {
				e.Pause(60, false)
			}
			must(t, e.PostponeActiveRest())
			if e.HasRest() || e.State.RemainingSeconds != 300 || e.Summary(1).InterruptedCount != 1 || e.Summary(1).RestSeconds != 4 {
				t.Fatal("postponed break state or history is incorrect", e.State, e.Summary(1))
			}
			if paused {
				if e.State.Status != "paused" || e.State.PauseUntil == nil {
					t.Fatal("postponing should preserve the pause", e.State)
				}
				step(t, e, n, 60)
			}
			step(t, e, n, 270)
			if e.Alert == nil || e.Alert.Kind != "pre-rest" {
				t.Fatal("postponed break warning missing")
			}
			step(t, e, n, 30)
			if e.State.Status != "resting" {
				t.Fatal("postponed break did not start", e.State)
			}
		})
	}
}

func TestPostponeActiveRestRejectsForced(t *testing.T) {
	e, _ := testEngine(t)
	s := e.Settings
	s.RestPolicy = "forced"
	must(t, e.UpdateSettings(s))
	must(t, e.StartRest("manual"))
	if err := e.PostponeActiveRest(); err == nil || !e.HasRest() {
		t.Fatal("forced break was postponed", err, e.State)
	}
}
func TestOverlappingInactiveAndManualPause(t *testing.T) {
	e, n := testEngine(t)
	must(t, e.StartWork())
	step(t, e, n, 30)
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("suspended", true))
	must(t, e.SetInactive("suspended", false))
	if e.State.Status != "stopped" {
		t.Fatal("resumed while locked")
	}
	must(t, e.SetInactive("locked", false))
	if e.State.Status != "working" || e.State.RemainingSeconds != 3000 {
		t.Fatal(e.State)
	}
	e.Pause(0, false)
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("locked", false))
	if e.State.Status != "paused" {
		t.Fatal("manual pause lost")
	}
}
func TestPausedRestInterruptedOnce(t *testing.T) {
	e, n := testEngine(t)
	must(t, e.StartRest("manual"))
	step(t, e, n, 7)
	e.Pause(0, false)
	step(t, e, n, 5)
	must(t, e.SetInactive("locked", true))
	must(t, e.SetInactive("suspended", true))
	must(t, e.SetInactive("locked", false))
	must(t, e.SetInactive("suspended", false))
	if e.State.Status != "paused" || e.HasRest() {
		t.Fatal(e.State)
	}
	e.Resume()
	if e.State.Status != "working" {
		t.Fatal(e.State)
	}
	s := e.Summary(1)
	if s.InterruptedCount != 1 || s.RestSeconds != 7 {
		t.Fatal(s)
	}
}
func TestForcedAndResetRestOutcomes(t *testing.T) {
	e, _ := testEngine(t)
	s := e.Settings
	s.RestPolicy = "forced"
	must(t, e.UpdateSettings(s))
	must(t, e.StartRest("manual"))
	if e.EndRest(false) == nil {
		t.Fatal("forced rest skipped")
	}
	must(t, e.EndRest(true))
	if e.Summary(1).InterruptedCount != 1 {
		t.Fatal("emergency exit not counted")
	}
	must(t, e.StartRest("manual"))
	must(t, e.StartWork())
	if e.Summary(1).InterruptedCount != 2 {
		t.Fatal("reset left active record")
	}
}
func TestTomorrowUsesLocalMidnight(t *testing.T) {
	e, n := testEngine(t)
	must(t, e.StartWork())
	e.Pause(0, true)
	want := time.Date(2026, 10, 26, 0, 0, 0, 0, n.Location()).Unix()
	if e.State.PauseUntil == nil || *e.State.PauseUntil != want {
		t.Fatal(e.State)
	}
	*n = time.Unix(want, 0).In(n.Location())
	must(t, e.Tick())
	if e.State.Status != "working" {
		t.Fatal(e.State)
	}
}
func TestReminderQueueSnoozeAndStats(t *testing.T) {
	e, n := testEngine(t)
	r, err := e.SaveReminder(Reminder{Title: "喝水", Content: "水", IconKey: "bell", IntervalMinutes: 1, RequiresConfirmation: true, Enabled: true})
	must(t, err)
	must(t, e.StartWork())
	step(t, e, n, 60)
	if e.Alert == nil || e.Alert.Kind != "reminder" {
		t.Fatal("not delivered")
	}
	id := e.Alert.OccurrenceID
	must(t, e.SnoozeAlert(id))
	e.Pause(0, false)
	step(t, e, n, 100)
	if e.snoozed[id] != 600 {
		t.Fatal("snooze counted paused time")
	}
	e.Resume()
	step(t, e, n, 600)
	if e.Alert == nil || e.Alert.OccurrenceID != id {
		t.Fatal("not redelivered")
	}
	must(t, e.FinishAlert(id, "completed"))
	must(t, e.FinishAlert(id, "completed"))
	s := e.Summary(7)
	if s.ReminderCount != 1 || s.ConfirmationCount != 1 || s.CompletionRate == nil || *s.CompletionRate != 1 {
		t.Fatal(s)
	}
	step(t, e, n, 60)
	if e.Alert == nil {
		t.Fatal("second occurrence not scheduled")
	}
	must(t, e.DeleteReminder(r.ID))
	if e.Alert != nil || len(e.active) != 0 {
		t.Fatal("deleted reminder remained active")
	}
}
func TestPassiveAndActionableTimeouts(t *testing.T) {
	for _, confirmation := range []bool{false, true} {
		t.Run(map[bool]string{true: "actionable", false: "passive"}[confirmation], func(t *testing.T) {
			e, n := testEngine(t)
			_, err := e.SaveReminder(Reminder{Title: "Test", IconKey: "bell", IntervalMinutes: 1, Enabled: true, RequiresConfirmation: confirmation})
			must(t, err)
			must(t, e.StartWork())
			step(t, e, n, 60)
			id := e.Alert.OccurrenceID
			seconds := 5
			if confirmation {
				seconds = 15
			}
			step(t, e, n, seconds)
			o, _ := e.Occurrence(id)
			if o.Status != "expired" || e.Alert != nil {
				t.Fatal(o)
			}
			s := e.Summary(1)
			if confirmation && s.ConfirmationRequiredCount != 1 {
				t.Fatal(s)
			}
			if !confirmation && s.CompletionRate != nil {
				t.Fatal("passive rate should be unavailable")
			}
		})
	}
}
func TestReminderWaitsBeforeBreak(t *testing.T) {
	e, n := testEngine(t)
	r, err := e.SaveReminder(Reminder{Title: "Test", IconKey: "bell", IntervalMinutes: 1, Enabled: true})
	must(t, err)
	must(t, e.StartWork())
	e.elapsed[r.ID] = 59
	e.State.RoundEndAt = ptr(n.Unix() + 30)
	step(t, e, n, 1)
	if len(e.queue) != 1 || e.Alert == nil || e.Alert.Kind != "pre-rest" {
		t.Fatal("reminder displaced break warning")
	}
}
func TestValidationUnicodeAndLimits(t *testing.T) {
	e, _ := testEngine(t)
	r := Reminder{Title: "水", IconKey: "bell", IntervalMinutes: 1}
	for range 18 {
		_, err := e.SaveReminder(r)
		must(t, err)
	}
	if _, err := e.SaveReminder(r); err == nil {
		t.Fatal("more than 20 reminders")
	}
	s := e.Settings
	s.RestSeconds = 55
	if e.UpdateSettings(s) == nil {
		t.Fatal("invalid duration accepted")
	}
	r.Title = ""
	if r.Validate() == nil {
		t.Fatal("empty title")
	}
	r.Title = "水"
	r.IntervalMinutes = 241
	if r.Validate() == nil {
		t.Fatal("interval out of bounds")
	}
}
func TestStorageBackupAndFailure(t *testing.T) {
	dir := t.TempDir()
	s := Store{dir}
	must(t, s.Write("doc.json", map[string]int{"v": 1}))
	must(t, s.Write("doc.json", map[string]int{"v": 2}))
	must(t, os.WriteFile(filepath.Join(dir, "doc.json"), []byte("bad"), 0600))
	var v map[string]int
	found, err := s.Read("doc.json", &v, nil)
	must(t, err)
	if !found || v["v"] != 1 {
		t.Fatal(v)
	}
	e, _ := testEngine(t)
	old := e.Settings
	e.Store.Dir = filepath.Join(dir, "not-a-directory")
	must(t, os.WriteFile(e.Store.Dir, []byte("x"), 0600))
	s2 := old
	s2.WorkMinutes = 60
	if e.UpdateSettings(s2) == nil || !reflect.DeepEqual(e.Settings, old) {
		t.Fatal("failed write changed state")
	}
}
func TestCrashRecoveryAndCrossMidnight(t *testing.T) {
	e, n := testEngine(t)
	*n = time.Date(2026, 10, 25, 23, 59, 57, 0, n.Location())
	must(t, e.StartRest("manual"))
	step(t, e, n, 5)
	must(t, e.EndRest(false))
	s := e.Summary(7)
	if s.SkippedCount != 1 || s.Days[5].RestSeconds != 5 || s.Days[6].RestSeconds != 0 {
		t.Fatal(s)
	}
	must(t, e.StartRest("manual"))
	step(t, e, n, 30)
	again, err := Open(e.Store.Dir, e.Now, "zh-CN")
	must(t, err)
	s = again.Summary(1)
	if s.InterruptedCount != 1 || s.RestSeconds != 30 {
		t.Fatal(s)
	}
	_, err = e.SaveReminder(Reminder{Title: "Unfinished", IconKey: "bell", IntervalMinutes: 1, Enabled: true})
	must(t, err)
	must(t, e.StartWork())
	step(t, e, n, 60)
	id := e.Alert.OccurrenceID
	again, err = Open(e.Store.Dir, e.Now, "zh-CN")
	must(t, err)
	o, _ := again.Occurrence(id)
	if o.Status != "expired" {
		t.Fatal(o)
	}
}
func TestLegacyFixtureRetainsNulls(t *testing.T) {
	e, _ := testEngine(t)
	b, err := json.Marshal(e.ListReminders()[0])
	must(t, err)
	var fields map[string]any
	must(t, json.Unmarshal(b, &fields))
	if _, ok := fields["deletedAt"]; !ok || fields["deletedAt"] != nil {
		t.Fatal(string(b))
	}
}
