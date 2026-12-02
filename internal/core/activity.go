package core

import (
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
func (e *Engine) loadActivity() error {
	cutoff := date(e.Now().AddDate(0, 0, -89))
	for _, folder := range []string{"rest-activity", "reminder-activity"} {
		days, err := e.Store.Days(folder)
		if err != nil {
			return err
		}
		for _, key := range days {
			if key < cutoff {
				continue
			}
			if folder == "rest-activity" {
				d := RestDay{}
				found, err := e.Store.Read(folder+"/"+key+".json", &d, func() error {
					if d.SchemaVersion != 1 {
						return locales.WrapError(ErrUnsupportedSchema, "errorUnsupportedRestSchema", map[string]any{"version": d.SchemaVersion})
					}
					if d.Date != key {
						return locales.Error("errorInvalidRestDate")
					}
					for _, s := range d.Sessions {
						if s.ActiveSeconds < 0 || s.PlannedSeconds < 0 {
							return locales.Error("errorInvalidRestDuration")
						}
					}
					return nil
				})
				if err != nil {
					return err
				}
				if !found {
					continue
				}
				changed := false
				for i := range d.Sessions {
					if d.Sessions[i].Outcome == "active" {
						d.Sessions[i].Outcome = "interrupted"
						d.Sessions[i].EndedAt = ptr(e.Now().Unix())
						changed = true
					}
				}
				if changed {
					if err = e.Store.Write(folder+"/"+key+".json", d); err != nil {
						return err
					}
				}
				e.restDays[key] = d
			} else {
				d := ReminderDay{}
				found, err := e.Store.Read(folder+"/"+key+".json", &d, func() error {
					if d.SchemaVersion != 1 {
						return locales.WrapError(ErrUnsupportedSchema, "errorUnsupportedReminderActivitySchema", map[string]any{"version": d.SchemaVersion})
					}
					if d.Date != key {
						return locales.Error("errorInvalidReminderDate")
					}
					return nil
				})
				if err != nil {
					return err
				}
				if !found {
					continue
				}
				changed := false
				for i := range d.Occurrences {
					if !d.Occurrences[i].Terminal() {
						d.Occurrences[i].Status = "expired"
						d.Occurrences[i].EndedAt = ptr(e.Now().Unix())
						changed = true
					}
				}
				if changed {
					if err = e.Store.Write(folder+"/"+key+".json", d); err != nil {
						return err
					}
				}
				e.reminderDays[key] = d
			}
		}
	}
	return nil
}
func (e *Engine) beginRest(source string) error {
	if source != "scheduled" && source != "manual" {
		return locales.Error("errorInvalidRestSource")
	}
	if err := e.finishRest("interrupted"); err != nil {
		return err
	}
	key := date(e.Now())
	d, ok := e.restDays[key]
	if !ok {
		d = RestDay{SchemaVersion: 1, Date: key, Sessions: []RestSession{}}
	}
	r := RestSession{ID: newID(), Source: source, PlannedSeconds: e.Settings.RestSeconds, StartedAt: e.Now().Unix(), Outcome: "active"}
	d.Sessions = append(slices.Clone(d.Sessions), r)
	if err := e.Store.Write("rest-activity/"+key+".json", d); err != nil {
		return err
	}
	e.restDays[key] = d
	e.activeRestID = r.ID
	e.activeRestDate = key
	return nil
}
func (e *Engine) tickRest() error {
	if e.activeRestID == "" {
		return nil
	}
	d := e.restDays[e.activeRestDate]
	d.Sessions = slices.Clone(d.Sessions)
	for i := range d.Sessions {
		if d.Sessions[i].ID == e.activeRestID {
			d.Sessions[i].ActiveSeconds++
			if d.Sessions[i].ActiveSeconds%30 == 0 {
				if err := e.Store.Write("rest-activity/"+d.Date+".json", d); err != nil {
					return err
				}
			}
			break
		}
	}
	e.restDays[d.Date] = d
	return nil
}
func (e *Engine) finishRest(outcome string) error {
	if e.activeRestID == "" {
		return nil
	}
	d := e.restDays[e.activeRestDate]
	d.Sessions = slices.Clone(d.Sessions)
	for i := range d.Sessions {
		if d.Sessions[i].ID == e.activeRestID {
			d.Sessions[i].Outcome = outcome
			d.Sessions[i].EndedAt = ptr(e.Now().Unix())
			break
		}
	}
	if err := e.Store.Write("rest-activity/"+d.Date+".json", d); err != nil {
		return err
	}
	e.restDays[d.Date] = d
	e.activeRestID = ""
	e.activeRestDate = ""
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
		if a.ReminderCount != b.ReminderCount {
			return b.ReminderCount - a.ReminderCount
		}
		if a.ReminderTitle < b.ReminderTitle {
			return -1
		}
		if a.ReminderTitle > b.ReminderTitle {
			return 1
		}
		return 0
	})
	s.CompletionRate = ratio(s.ConfirmationCount, s.ConfirmationRequiredCount)
	return s
}
