package core

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"qingxi-mygo/locales"
	"slices"
	"strings"
	"time"
)

const StatusIdle = "idle"
const idleThreshold = 2 * time.Minute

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
	activeRestDate                    string
	locked, suspended, restartPending bool
	lastCleanup                       string
	week                              workWeek
	scheduleWindow                    string
	scheduleResetPending              bool
	idleSince                         time.Time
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
	e.week, err = e.Settings.ActiveSchedule.compile()
	if err != nil {
		return nil, err
	}
	e.scheduleWindow = e.week.window(e.Now())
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
		if err = e.writeReminders(ReminderDocument{SchemaVersion: 1, Reminders: e.defaults()}); err != nil {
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
	m := e.Messages()
	return []Reminder{
		{ID: newID(), PresetKind: ptr("blink"), IconKey: "bell", Title: m.PresetBlinkTitle(), Content: m.PresetBlinkContent(), IntervalMinutes: 10, CreatedAt: now, UpdatedAt: now},
		{ID: newID(), PresetKind: ptr("water"), IconKey: "bell", Title: m.PresetWaterTitle(), Content: m.PresetWaterContent(), IntervalMinutes: 60, RequiresConfirmation: true, CreatedAt: now + 1, UpdatedAt: now + 1},
	}
}
func (e *Engine) UpdateSettings(s Settings) error {
	week, err := s.validatedWeek()
	if err != nil {
		return err
	}
	if err := e.Store.Write("settings.json", s); err != nil {
		return err
	}
	s.ActiveSchedule.AdditionalPeriods = slices.Clone(s.ActiveSchedule.AdditionalPeriods)
	e.Settings, e.week = s, week
	if !s.SmartPauseEnabled && e.State.Status == StatusIdle {
		e.Resume()
	}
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
		return cmp.Compare(a.CreatedAt, b.CreatedAt)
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
	i := e.reminderIndex(r.ID)
	if r.ID == "" {
		if len(e.ListReminders()) >= 20 {
			return r, locales.Error("errorTooManyReminders")
		}
		r.ID, r.CreatedAt = newID(), e.Now().Unix()
	} else {
		if i < 0 {
			return r, locales.Error("errorReminderNotFound")
		}
		old := e.reminders.Reminders[i]
		r.CreatedAt, r.PresetKind = old.CreatedAt, old.PresetKind
	}
	r.DeletedAt, r.UpdatedAt = nil, e.Now().Unix()
	return r, e.replaceReminder(i, r)
}
func (e *Engine) reminderIndex(id string) int {
	return slices.IndexFunc(e.reminders.Reminders, func(r Reminder) bool { return r.ID == id && r.DeletedAt == nil })
}
func (e *Engine) DeleteReminder(id string) error {
	i := e.reminderIndex(id)
	if i < 0 {
		return locales.Error("errorReminderNotFound")
	}
	r := e.reminders.Reminders[i]
	r.UpdatedAt = e.Now().Unix()
	r.DeletedAt, r.Enabled = ptr(r.UpdatedAt), false
	return e.replaceReminder(i, r)
}
func replaceOrAppend[T any](items []T, i int, value T) []T {
	next := slices.Clone(items)
	if i < 0 {
		return append(next, value)
	}
	next[i] = value
	return next
}

func (e *Engine) replaceReminder(i int, r Reminder) error {
	d := e.reminders
	d.Reminders = replaceOrAppend(d.Reminders, i, r)
	if id, ok := e.active[r.ID]; ok {
		if err := e.FinishAlert(id, "dismissed"); err != nil {
			return err
		}
	}
	if err := e.writeReminders(d); err != nil {
		return err
	}
	delete(e.elapsed, r.ID)
	return nil
}
func (e *Engine) writeReminders(d ReminderDocument) error {
	if err := e.Store.Write("reminders.json", d); err != nil {
		return err
	}
	e.reminders = d
	return nil
}
func round(status string, start, seconds int64) State {
	return State{Status: status, RoundStartAt: ptr(start), RoundEndAt: ptr(start + seconds), RemainingSeconds: seconds}
}
func (e *Engine) workOrWait(now time.Time) {
	if e.week.window(now) == "" {
		e.State = State{Status: StatusOutsideSchedule}
		return
	}
	e.State = round("working", now.Unix(), int64(e.Settings.WorkMinutes*60))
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
	if err := e.updateRest("interrupted"); err != nil {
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
	if err := e.updateRest("interrupted"); err != nil {
		return err
	}
	if e.State.Status == "paused" {
		e.State.setPausedRound("working", postponeSeconds)
	} else {
		e.State = round("working", now.Unix(), postponeSeconds)
	}
	e.Alert = nil
	return nil
}
func (e *Engine) StartRest(source string) error {
	if e.locked || e.suspended {
		return locales.Error("errorSystemInactive")
	}
	if source == "scheduled" && e.week.window(e.Now()) == "" {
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
	e.State = round("resting", e.Now().Unix(), int64(e.Settings.RestSeconds))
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
	if err := e.updateRest(outcome); err != nil {
		return err
	}
	e.workOrWait(e.Now())
	return nil
}
func (e *Engine) HasRest() bool {
	return e.State.Status == "resting" || (e.State.Status == "paused" && e.State.PreviousStatus != nil && *e.State.PreviousStatus == "resting")
}
func (s *State) setPausedRound(status string, seconds int64) {
	s.PreviousStatus, s.RemainingSeconds = ptr(status), seconds
	s.PreRestReminderShown = false
}
func (e *Engine) Pause(seconds int64, tomorrow bool) {
	if e.State.Status == "paused" || e.State.Status == "stopped" || e.State.Status == StatusOutsideSchedule {
		return
	}
	n := e.Now()
	if e.State.RoundEndAt != nil {
		e.State.RemainingSeconds = max(0, *e.State.RoundEndAt-n.Unix())
	}
	if e.State.Status != StatusIdle {
		e.State.PreviousStatus = ptr(e.State.Status)
	}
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
	if e.locked || e.suspended || (e.State.Status != "paused" && e.State.Status != StatusIdle) {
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
	if status == "working" && e.week.window(now) == "" {
		e.State = State{Status: StatusOutsideSchedule}
		return
	}
	resumed := round(status, now.Unix(), e.State.RemainingSeconds)
	resumed.PreRestReminderShown = e.State.PreRestReminderShown
	e.State = resumed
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
			persistenceErr = e.updateRest("interrupted")
		}
		e.restartPending = e.State.Status == "working" || e.State.Status == "resting" || e.State.Status == StatusIdle
		if e.restartPending {
			e.State = State{Status: "stopped", RemainingSeconds: int64(e.Settings.WorkMinutes * 60)}
		} else if hadRest {
			e.State.setPausedRound("working", int64(e.Settings.WorkMinutes*60))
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
	_, err := e.TickWithIdle(0)
	return err
}

// TickWithIdle reports a natural break completion only after its record was saved.
func (e *Engine) TickWithIdle(idle time.Duration) (completed bool, err error) {
	now := e.Now()
	n := now.Unix()
	if err := e.syncSchedule(now); err != nil {
		return false, err
	}
	if date(now) != e.lastCleanup {
		if err := e.cleanup(); err != nil {
			return false, err
		}
	}
	if e.restartPending && !e.locked && !e.suspended {
		return false, e.StartWork()
	}
	if e.State.Status == StatusOutsideSchedule {
		if e.scheduleWindow != "" && !e.locked && !e.suspended {
			e.workOrWait(now)
		}
		return false, nil
	}
	if e.Settings.SmartPauseEnabled && e.State.Status == "working" && idle >= idleThreshold {
		e.Pause(0, false)
		e.State.Status = StatusIdle
		e.idleSince = now.Add(-idle)
		if e.Alert != nil && e.Alert.Kind == "pre-rest" {
			e.Alert = nil
			e.State.PreRestReminderShown = false
		}
	}
	if e.State.Status == StatusIdle {
		if err := e.tickReminders(now); err != nil {
			return false, err
		}
		if idle < idleThreshold {
			// On return the OS idle counter has already restarted.
			if now.Add(-idle).Sub(e.idleSince) >= time.Duration(e.Settings.RestSeconds)*time.Second {
				e.workOrWait(now)
			} else {
				e.Resume()
			}
		}
		return false, nil
	}
	if e.Alert != nil && e.Alert.Kind == "pre-rest" {
		if e.State.Status == "working" && !e.inCurrentSchedule(now, *e.State.RoundEndAt) {
			e.Alert = nil
			e.State.PreRestReminderShown = false
		} else if e.Alert.Deadline.Unix() <= n {
			// Expire on the countdown's second even if this tick arrived a few
			// milliseconds earlier than the one that displayed the warning.
			e.Alert = nil
		}
	}
	if e.State.Status == "paused" && e.State.PauseUntil != nil && *e.State.PauseUntil <= n {
		e.Resume()
		return false, nil
	}
	if e.State.Status == "resting" {
		if err := e.updateRest(""); err != nil {
			return false, err
		}
	}
	if e.State.RoundEndAt == nil {
		return false, nil
	}
	e.State.RemainingSeconds = max(0, *e.State.RoundEndAt-n)
	switch {
	case e.State.RemainingSeconds == 0 && e.State.Status == "working":
		if err := e.StartRest("scheduled"); err != nil {
			return false, err
		}
	case e.State.RemainingSeconds == 0:
		if err := e.updateRest("completed"); err != nil {
			return false, err
		}
		completed = true
		e.workOrWait(now)
	case e.State.Status == "working" && e.State.RemainingSeconds <= 30 && !e.State.PreRestReminderShown && e.inCurrentSchedule(now, *e.State.RoundEndAt):
		e.State.PreRestReminderShown = true
		e.Alert = &Alert{Kind: "pre-rest", Icon: "monitorOff", Message: e.PreRestNotice(), Deadline: now.Add(PreRestAlertDuration)}
	}
	return completed, e.tickReminders(now)
}
func (e *Engine) PreRestNotice() string {
	return e.Messages().PreRestNotice(30, FormatDuration(e.Settings.RestSeconds, e.Locale()))
}
func (e *Engine) Shutdown() error    { return e.updateRest("interrupted") }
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
	now := e.Now()
	cutoff := date(now.AddDate(0, 0, -89))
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
				if d == e.activeRestDate {
					e.activeRestDate = ""
				}
				delete(e.restDays, d)
				delete(e.reminderDays, d)
			}
		}
	}
	expired := now.AddDate(0, 0, -90).Unix()
	d := e.reminders
	d.Reminders = slices.DeleteFunc(slices.Clone(d.Reminders), func(r Reminder) bool { return r.DeletedAt != nil && *r.DeletedAt < expired })
	if len(d.Reminders) != len(e.reminders.Reminders) {
		if err := e.writeReminders(d); err != nil {
			return err
		}
	}
	e.lastCleanup = date(now)
	return nil
}
