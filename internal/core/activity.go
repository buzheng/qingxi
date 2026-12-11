package core

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"qingxi-mygo/locales"
	"slices"
	"time"
)

func removeIfExists(p string) error {
	err := os.Remove(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
func loadDays[T any](e *Engine, folder string, days map[string]T, recoverDay func(*T, string) (bool, error)) error {
	keys, err := e.Store.Days(folder)
	if err != nil {
		return err
	}
	cutoff := date(e.Now().AddDate(0, 0, -89))
	for _, key := range keys {
		if key < cutoff {
			continue
		}
		path := folder + "/" + key + ".json"
		var day T
		var changed bool
		found, err := e.Store.Read(path, &day, func() error {
			var err error
			changed, err = recoverDay(&day, key)
			return err
		})
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		if changed {
			if err := e.Store.Write(path, day); err != nil {
				return err
			}
		}
		days[key] = day
	}
	return nil
}

func (e *Engine) loadActivity() error {
	err := loadDays(e, "rest-activity", e.restDays, func(d *RestDay, key string) (bool, error) {
		if d.SchemaVersion != 1 {
			return false, locales.WrapError(ErrUnsupportedSchema, "errorUnsupportedRestSchema", map[string]any{"version": d.SchemaVersion})
		}
		if d.Date != key {
			return false, locales.Error("errorInvalidRestDate")
		}
		changed := false
		for i := range d.Sessions {
			s := &d.Sessions[i]
			if s.ActiveSeconds < 0 || s.PlannedSeconds < 0 {
				return false, locales.Error("errorInvalidRestDuration")
			}
			if s.Outcome == "active" {
				s.Outcome, s.EndedAt = "interrupted", ptr(e.Now().Unix())
				changed = true
			}
		}
		return changed, nil
	})
	if err != nil {
		return err
	}
	return loadDays(e, "reminder-activity", e.reminderDays, func(d *ReminderDay, key string) (bool, error) {
		if d.SchemaVersion != 1 {
			return false, locales.WrapError(ErrUnsupportedSchema, "errorUnsupportedReminderActivitySchema", map[string]any{"version": d.SchemaVersion})
		}
		if d.Date != key {
			return false, locales.Error("errorInvalidReminderDate")
		}
		changed := false
		for i := range d.Occurrences {
			o := &d.Occurrences[i]
			if !o.Terminal() {
				o.Status, o.EndedAt = "expired", ptr(e.Now().Unix())
				changed = true
			}
		}
		return changed, nil
	})
}
func (e *Engine) beginRest(source string) error {
	if source != "scheduled" && source != "manual" {
		return locales.Error("errorInvalidRestSource")
	}
	if err := e.updateRest("interrupted"); err != nil {
		return err
	}
	key := date(e.Now())
	d, ok := e.restDays[key]
	if !ok {
		d = RestDay{SchemaVersion: 1, Date: key}
	}
	r := RestSession{ID: newID(), Source: source, PlannedSeconds: e.Settings.RestSeconds, StartedAt: e.Now().Unix(), Outcome: "active"}
	d.Sessions = replaceOrAppend(d.Sessions, -1, r)
	if err := e.Store.Write("rest-activity/"+key+".json", d); err != nil {
		return err
	}
	e.restDays[key] = d
	e.activeRestDate = key
	return nil
}

// The active session is always the last one appended on its start date.
// An empty outcome records one second, checkpointing every 30 seconds.
func (e *Engine) updateRest(outcome string) error {
	if e.activeRestDate == "" {
		return nil
	}
	d := e.restDays[e.activeRestDate]
	i := len(d.Sessions) - 1
	session := d.Sessions[i]
	if outcome == "" {
		session.ActiveSeconds++
		if session.ActiveSeconds%30 != 0 {
			d.Sessions[i] = session
			return nil
		}
	} else {
		session.Outcome, session.EndedAt = outcome, ptr(e.Now().Unix())
	}
	d.Sessions = replaceOrAppend(d.Sessions, i, session)
	if err := e.Store.Write("rest-activity/"+d.Date+".json", d); err != nil {
		return err
	}
	e.restDays[d.Date] = d
	if outcome != "" {
		e.activeRestDate = ""
	}
	return nil
}
func (e *Engine) Summary(days int) Summary {
	days = min(90, max(1, days))
	s := Summary{Days: []DaySummary{}, ByReminder: []ReminderSummary{}}
	by := map[string]ReminderSummary{}
	today := e.Now()
	y, m, d := today.Date()
	base := time.Date(y, m, d, 12, 0, 0, 0, today.Location())
	for i := days - 1; i >= 0; i-- {
		key := date(base.AddDate(0, 0, -i))
		day := DaySummary{Date: key}
		for _, r := range e.restDays[key].Sessions {
			if r.Outcome == "active" {
				continue
			}
			day.TotalCount++
			day.RestSeconds += r.ActiveSeconds
			switch r.Outcome {
			case "completed":
				day.CompletedCount++
			case "skipped":
				day.SkippedCount++
			case "interrupted":
				day.InterruptedCount++
			}
			if r.Source == "manual" {
				s.ManualCount++
			} else {
				s.ScheduledCount++
			}
		}
		s.Days = append(s.Days, day)
		s.TotalCount += day.TotalCount
		s.CompletedCount += day.CompletedCount
		s.SkippedCount += day.SkippedCount
		s.InterruptedCount += day.InterruptedCount
		s.RestSeconds += day.RestSeconds
		for _, o := range e.reminderDays[key].Occurrences {
			r := by[o.ReminderID]
			r.ReminderID = o.ReminderID
			if r.ReminderTitle == "" {
				r.ReminderTitle = o.ReminderTitle
			}
			r.ReminderCount++
			if o.RequiresConfirmation && o.Terminal() {
				r.ConfirmationRequiredCount++
				if o.Status == "completed" {
					r.ConfirmationCount++
				}
			}
			by[o.ReminderID] = r
		}
	}
	for _, r := range by {
		r.CompletionRate = ratio(r.ConfirmationCount, r.ConfirmationRequiredCount)
		s.ReminderCount += r.ReminderCount
		s.ConfirmationRequiredCount += r.ConfirmationRequiredCount
		s.ConfirmationCount += r.ConfirmationCount
		s.ByReminder = append(s.ByReminder, r)
	}
	slices.SortFunc(s.ByReminder, func(a, b ReminderSummary) int {
		return cmp.Or(cmp.Compare(b.ReminderCount, a.ReminderCount), cmp.Compare(a.ReminderTitle, b.ReminderTitle))
	})
	s.CompletionRate = ratio(s.ConfirmationCount, s.ConfirmationRequiredCount)
	return s
}
