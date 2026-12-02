package core

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"qingxi-mygo/locales"
	"slices"
	"strings"
	"time"
)

// Engine has one owner (the UI thread in the desktop app). No native calls or
// real clock reads occur here; tests can advance Now without sleeping.
type Engine struct {
	Store                             Store
	Now                               func() time.Time
	SystemLanguage                    string
	Settings                          Settings
	State                             State
	Alert                             *Alert
	reminders                         ReminderDocument
	reminderDays                      map[string]ReminderDay
	restDays                          map[string]RestDay
	elapsed                           map[string]int64
	active                            map[string]string
	snoozed                           map[string]int64
	queue                             []string
	currentID                         string
	currentDeadline                   int64
	restMessage                       string
	activeRestID, activeRestDate      string
	locked, suspended, restartPending bool
	lastCleanup                       string
	scheduleWindow                    string
	scheduleResetPending              bool
}

func Open(dir string, now func() time.Time, systemLanguage string) (*Engine, error) {
	if now == nil {
		now = time.Now
	}
	e := &Engine{Store: Store{dir}, Now: now, SystemLanguage: systemLanguage, reminderDays: map[string]ReminderDay{}, restDays: map[string]RestDay{}, elapsed: map[string]int64{}, active: map[string]string{}, snoozed: map[string]int64{}}
	var err error
	e.Settings, err = loadSettings(e.Store)
	if err != nil {
		return nil, err
	}
	e.State = State{Status: "stopped", RemainingSeconds: int64(e.Settings.WorkMinutes * 60)}
	e.scheduleWindow = e.Settings.ActiveSchedule.window(e.Now())
	e.reminders = ReminderDocument{SchemaVersion: 1, Reminders: []Reminder{}}
	found, err := e.Store.Read("reminders.json", &e.reminders, func() error {
		if e.reminders.SchemaVersion != 1 {
			return locales.WrapError(ErrUnsupportedSchema, "errorUnsupportedReminderSchema", map[string]any{"version": e.reminders.SchemaVersion})
		}
		ids := map[string]bool{}
		count := 0
		for i := range e.reminders.Reminders {
			r := &e.reminders.Reminders[i]
			if r.IconKey == "" {
				r.IconKey = "bell"
			}
			if r.ID == "" || ids[r.ID] {
				return locales.Error("errorInvalidReminderID")
			}
			ids[r.ID] = true
			if r.DeletedAt == nil {
				count++
				if err := r.Validate(); err != nil {
					return err
				}
			}
		}
		if count > 20 {
			return locales.Error("errorTooManyReminders")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !found {
		e.reminders = ReminderDocument{SchemaVersion: 1, Reminders: e.defaults()}
		if err = e.Store.Write("reminders.json", e.reminders); err != nil {
			return nil, err
		}
	}
	if err = e.loadActivity(); err != nil {
		return nil, err
	}
	if err = e.cleanup(); err != nil {
		return nil, err
	}
	return e, nil
}
func (e *Engine) Locale() string {
	language := e.Settings.Language
	if language == "system" {
		language = e.SystemLanguage
	}
	return locales.Match([]string{language})
}
func (e *Engine) Messages() locales.Messages { return locales.In(e.Locale()) }
func (e *Engine) defaults() []Reminder {
	now := e.Now().Unix()
	return []Reminder{
		{ID: newID(), PresetKind: ptr("blink"), IconKey: "bell", Title: e.Messages().PresetBlinkTitle(), Content: e.Messages().PresetBlinkContent(), IntervalMinutes: 10, CreatedAt: now, UpdatedAt: now},
		{ID: newID(), PresetKind: ptr("water"), IconKey: "bell", Title: e.Messages().PresetWaterTitle(), Content: e.Messages().PresetWaterContent(), IntervalMinutes: 60, RequiresConfirmation: true, CreatedAt: now + 1, UpdatedAt: now + 1},
	}
}
func (e *Engine) UpdateSettings(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := e.Store.Write("settings.json", s); err != nil {
		return err
	}
	e.Settings = s
	return nil
}
func (e *Engine) ListReminders() []Reminder {
	r := []Reminder{}
	for _, v := range e.reminders.Reminders {
		if v.DeletedAt == nil {
			r = append(r, v)
		}
	}
	slices.SortStableFunc(r, func(a, b Reminder) int {
		if a.CreatedAt < b.CreatedAt {
			return -1
		}
		if a.CreatedAt > b.CreatedAt {
			return 1
		}
		return 0
	})
	return r
}
func (e *Engine) SaveReminder(r Reminder) (Reminder, error) {
	if r.IconKey == "" {
		r.IconKey = "bell"
	}
	r.Title = strings.TrimSpace(r.Title)
	r.Content = strings.TrimSpace(r.Content)
	if err := r.Validate(); err != nil {
		return r, err
	}
	d := e.reminders
	d.Reminders = slices.Clone(d.Reminders)
	index := -1
	for i, v := range d.Reminders {
		if v.ID == r.ID && v.DeletedAt == nil {
			index = i
			break
		}
	}
	if r.ID != "" && index < 0 {
		return r, locales.Error("errorReminderNotFound")
	}
	if index < 0 {
		if len(e.ListReminders()) >= 20 {
			return r, locales.Error("errorTooManyReminders")
		}
		r.ID = newID()
		r.CreatedAt = e.Now().Unix()
	} else {
		r.CreatedAt = d.Reminders[index].CreatedAt
		r.PresetKind = d.Reminders[index].PresetKind
	}
	r.UpdatedAt = e.Now().Unix()
	r.DeletedAt = nil
	if index < 0 {
		d.Reminders = append(d.Reminders, r)
	} else {
		d.Reminders[index] = r
	}
	if err := e.cancelReminder(r.ID); err != nil {
		return r, err
	}
	if err := e.Store.Write("reminders.json", d); err != nil {
		return r, err
	}
	e.reminders = d
	e.elapsed[r.ID] = 0
	return r, nil
}
func (e *Engine) DeleteReminder(id string) error {
	d := e.reminders
	d.Reminders = slices.Clone(d.Reminders)
	found := false
	for i := range d.Reminders {
		if d.Reminders[i].ID == id && d.Reminders[i].DeletedAt == nil {
			d.Reminders[i].DeletedAt = ptr(e.Now().Unix())
			d.Reminders[i].UpdatedAt = e.Now().Unix()
			d.Reminders[i].Enabled = false
			found = true
			break
		}
	}
	if !found {
		return locales.Error("errorReminderNotFound")
	}
	if err := e.cancelReminder(id); err != nil {
		return err
	}
	if err := e.Store.Write("reminders.json", d); err != nil {
		return err
	}
	e.reminders = d
	delete(e.elapsed, id)
	return nil
}
func (e *Engine) workOrWait(now time.Time) {
	if e.Settings.ActiveSchedule.window(now) == "" {
		e.State = State{Status: StatusOutsideSchedule}
		return
	}
	n := now.Unix()
	e.State = State{Status: "working", RoundStartAt: ptr(n), RoundEndAt: ptr(n + int64(e.Settings.WorkMinutes*60)), RemainingSeconds: int64(e.Settings.WorkMinutes * 60)}
}
func (e *Engine) StartWork() error {
	if e.locked || e.suspended {
		e.restartPending = true
		return nil
	}
	now := e.Now()
	if err := e.syncSchedule(now); err != nil {
		return err
	}
	if e.scheduleWindow == "" && (e.HasRest() || e.State.Status == "paused") {
		e.restartPending = false
		return nil
	}
	if err := e.finishRest("interrupted"); err != nil {
		return err
	}
	e.restartPending = false
	e.Alert = nil
	e.workOrWait(now)
	return nil
}

const postponeSeconds = 5 * 60

func (e *Engine) CanPostponeRest() bool {
	return e.State.Status == "working" && e.inCurrentSchedule(e.Now(), *e.State.RoundEndAt+postponeSeconds)
}

func (e *Engine) PostponeRest() {
	if !e.CanPostponeRest() {
		return
	}
	*e.State.RoundEndAt += postponeSeconds
	e.State.RemainingSeconds = max(0, *e.State.RoundEndAt-e.Now().Unix())
	e.State.PreRestReminderShown = false
	e.Alert = nil
}
func (e *Engine) CanPostponeActiveRest() bool {
	return e.HasRest() && e.Settings.RestPolicy != "forced" && e.activeRestCanBePostponed(e.Now())
}

func (e *Engine) activeRestCanBePostponed(now time.Time) bool {
	start := now.Unix()
	if e.State.PauseUntil != nil {
		start = max(start, *e.State.PauseUntil)
	}
	return e.inCurrentSchedule(now, start+postponeSeconds)
}

func (e *Engine) PostponeActiveRest() error {
	if !e.HasRest() {
		return nil
	}
	if e.Settings.RestPolicy == "forced" {
		return locales.Error("errorForcedRest")
	}
	now := e.Now()
	if !e.activeRestCanBePostponed(now) {
		return nil
	}
	if err := e.finishRest("interrupted"); err != nil {
		return err
	}
	n := now.Unix()
	if e.State.Status == "paused" {
		e.State.PreviousStatus = ptr("working")
		e.State.RemainingSeconds = postponeSeconds
		e.State.PreRestReminderShown = false
	} else {
		e.State = State{Status: "working", RoundStartAt: ptr(n), RoundEndAt: ptr(n + postponeSeconds), RemainingSeconds: postponeSeconds}
	}
	e.Alert = nil
	return nil
}
func (e *Engine) StartRest(source string) error {
	if e.locked || e.suspended {
		return locales.Error("errorSystemInactive")
	}
	if source == "scheduled" && e.Settings.ActiveSchedule.window(e.Now()) == "" {
		return nil
	}
	if err := e.beginRest(source); err != nil {
		return err
	}
	messages := restMessageLines(e.Settings.RestMessages)
	e.restMessage = ""
	if len(messages) > 0 {
		e.restMessage = messages[rand.IntN(len(messages))]
	}
	n := e.Now().Unix()
	e.State = State{Status: "resting", RoundStartAt: ptr(n), RoundEndAt: ptr(n + int64(e.Settings.RestSeconds)), RemainingSeconds: int64(e.Settings.RestSeconds)}
	e.Alert = nil
	return nil
}

func restMessageLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// RestMessage is selected once per break and shared by all rest windows.
func (e *Engine) RestMessage() string {
	if e.restMessage != "" {
		return e.restMessage
	}
	return e.Messages().RestMessage()
}
func (e *Engine) EndRest(emergency bool) error {
	if !e.HasRest() {
		return nil
	}
	if !emergency && e.Settings.RestPolicy == "forced" {
		return locales.Error("errorForcedRest")
	}
	outcome := "skipped"
	if emergency {
		outcome = "interrupted"
	}
	if err := e.finishRest(outcome); err != nil {
		return err
	}
	e.workOrWait(e.Now())
	return nil
}
func (e *Engine) HasRest() bool {
	return e.State.Status == "resting" || (e.State.Status == "paused" && e.State.PreviousStatus != nil && *e.State.PreviousStatus == "resting")
}
func (e *Engine) Pause(seconds int64, tomorrow bool) {
	if e.State.Status == "paused" || e.State.Status == "stopped" || e.State.Status == StatusOutsideSchedule {
		return
	}
	n := e.Now()
	if e.State.RoundEndAt != nil {
		e.State.RemainingSeconds = max(0, *e.State.RoundEndAt-n.Unix())
	}
	e.State.PreviousStatus = ptr(e.State.Status)
	e.State.Status = "paused"
	e.State.RoundStartAt = nil
	e.State.RoundEndAt = nil
	e.setPauseUntil(n, seconds, tomorrow)
}

// PauseFor starts a pause or changes its deadline without changing the
// countdown or the state that will be resumed.
func (e *Engine) PauseFor(seconds int64, tomorrow bool) {
	if e.State.Status != "paused" {
		e.Pause(seconds, tomorrow)
		return
	}
	e.setPauseUntil(e.Now(), seconds, tomorrow)
}

func (e *Engine) setPauseUntil(n time.Time, seconds int64, tomorrow bool) {
	e.State.PauseUntil = nil
	if seconds > 0 {
		e.State.PauseUntil = ptr(n.Unix() + seconds)
	}
	if tomorrow {
		y, m, d := n.Date()
		e.State.PauseUntil = ptr(time.Date(y, m, d+1, 0, 0, 0, 0, n.Location()).Unix())
	}
}
func (e *Engine) Resume() {
	if e.locked || e.suspended || e.State.Status != "paused" {
		return
	}
	status := "working"
	if e.State.PreviousStatus != nil {
		status = *e.State.PreviousStatus
	}
	now := e.Now()
	if status == StatusOutsideSchedule {
		e.workOrWait(now)
		return
	}
	if status == "working" && e.Settings.ActiveSchedule.window(now) == "" {
		e.State = State{Status: StatusOutsideSchedule}
		return
	}
	n := now.Unix()
	e.State.Status = status
	e.State.PreviousStatus = nil
	e.State.PauseUntil = nil
	e.State.RoundStartAt = ptr(n)
	e.State.RoundEndAt = ptr(n + e.State.RemainingSeconds)
}
func (e *Engine) SetInactive(reason string, on bool) error {
	was := e.locked || e.suspended
	if reason == "locked" {
		e.locked = on
	} else if reason == "suspended" {
		e.suspended = on
	} else {
		return locales.Error("errorInvalidInactivityReason")
	}
	inactive := e.locked || e.suspended
	var persistenceErr error
	if on && !was {
		hadRest := e.HasRest()
		if hadRest {
			persistenceErr = e.finishRest("interrupted")
		}
		if e.State.Status == "working" || e.State.Status == "resting" {
			e.restartPending = true
			e.State = State{Status: "stopped", RemainingSeconds: int64(e.Settings.WorkMinutes * 60)}
		} else if hadRest {
			e.State.PreviousStatus = ptr("working")
			e.State.RemainingSeconds = int64(e.Settings.WorkMinutes * 60)
			e.State.PreRestReminderShown = false
			e.restartPending = false
		} else {
			e.restartPending = false
		}
		e.Alert = nil
	}
	if !inactive && e.restartPending {
		return e.StartWork()
	}
	if was && !inactive {
		now := e.Now()
		if err := e.syncSchedule(now); err != nil {
			return err
		}
		if e.State.Status == StatusOutsideSchedule {
			e.workOrWait(now)
		}
	}
	return persistenceErr
}
func (e *Engine) Tick() error {
	now := e.Now()
	n := now.Unix()
	if err := e.syncSchedule(now); err != nil {
		return err
	}
	if date(now) != e.lastCleanup {
		if err := e.cleanup(); err != nil {
			return err
		}
	}
	if e.restartPending && !e.locked && !e.suspended {
		return e.StartWork()
	}
	if e.State.Status == StatusOutsideSchedule {
		if e.scheduleWindow != "" && !e.locked && !e.suspended {
			e.workOrWait(now)
		}
		return nil
	}
	if e.Alert != nil && e.Alert.Kind == "pre-rest" {
		if e.State.Status == "working" && !e.inCurrentSchedule(now, *e.State.RoundEndAt) {
			e.Alert = nil
			e.State.PreRestReminderShown = false
		} else if e.Alert.Deadline <= n {
			e.Alert = nil
		}
	}
	if e.State.Status == "paused" && e.State.PauseUntil != nil && *e.State.PauseUntil <= n {
		e.Resume()
		return nil
	}
	if e.State.Status == "resting" {
		if err := e.tickRest(); err != nil {
			return err
		}
	}
	if (e.State.Status == "working" || e.State.Status == "resting") && e.State.RoundEndAt != nil {
		e.State.RemainingSeconds = max(0, *e.State.RoundEndAt-n)
		if e.State.RemainingSeconds == 0 {
			if e.State.Status == "working" {
				if err := e.StartRest("scheduled"); err != nil {
					return err
				}
			} else {
				if err := e.finishRest("completed"); err != nil {
					return err
				}
				e.workOrWait(now)
			}
		} else if e.State.Status == "working" && e.State.RemainingSeconds <= 30 && !e.State.PreRestReminderShown && e.inCurrentSchedule(now, *e.State.RoundEndAt) {
			e.State.PreRestReminderShown = true
			e.Alert = &Alert{Kind: "pre-rest", Icon: "monitorOff", Message: e.Messages().PreRestNotice(30, FormatDuration(e.Settings.RestSeconds, e.Locale())), Deadline: n + 5}
		}
	}
	return e.tickReminders(now)
}
func (e *Engine) Shutdown() error    { return e.finishRest("interrupted") }
func FormatCountdown(n int64) string { n = max(0, n); return fmt.Sprintf("%02d:%02d", n/60, n%60) }
func FormatDuration(n int, language string) string {
	m := locales.In(language)
	if n < 60 {
		return m.DurationSeconds(n)
	}
	if n%60 == 0 {
		return m.DurationMinutes(n / 60)
	}
	return m.DurationMinutesSeconds(n/60, n%60)
}
func (e *Engine) cleanup() error {
	cutoff := date(e.Now().AddDate(0, 0, -89))
	for _, folder := range []string{"rest-activity", "reminder-activity"} {
		days, err := e.Store.Days(folder)
		if err != nil {
			return err
		}
		for _, d := range days {
			if d < cutoff {
				for _, suffix := range []string{".json", ".json.bak"} {
					if err := removeIfExists(filepath.Join(e.Store.Dir, folder, d+suffix)); err != nil {
						return err
					}
				}
				delete(e.restDays, d)
				delete(e.reminderDays, d)
			}
		}
	}
	d := e.reminders
	d.Reminders = slices.DeleteFunc(slices.Clone(d.Reminders), func(r Reminder) bool { return r.DeletedAt != nil && *r.DeletedAt < e.Now().AddDate(0, 0, -90).Unix() })
	if len(d.Reminders) != len(e.reminders.Reminders) {
		if err := e.Store.Write("reminders.json", d); err != nil {
			return err
		}
		e.reminders = d
	}
	e.lastCleanup = date(e.Now())
	return nil
}
