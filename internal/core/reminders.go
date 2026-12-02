package core

import (
	"qingxi-mygo/locales"
	"slices"
	"strings"
	"time"
)

func (e *Engine) Occurrence(id string) (Occurrence, bool) {
	for _, d := range e.reminderDays {
		for _, o := range d.Occurrences {
			if o.ID == id {
				return o, true
			}
		}
	}
	return Occurrence{}, false
}
func (e *Engine) updateOccurrence(id string, fn func(*Occurrence) error) error {
	for key, d := range e.reminderDays {
		for i, o := range d.Occurrences {
			if o.ID != id {
				continue
			}
			d.Occurrences = slices.Clone(d.Occurrences)
			if err := fn(&d.Occurrences[i]); err != nil {
				return err
			}
			if err := e.Store.Write("reminder-activity/"+key+".json", d); err != nil {
				return err
			}
			e.reminderDays[key] = d
			return nil
		}
	}
	return locales.Error("errorOccurrenceNotFound")
}
func (e *Engine) FinishAlert(id, status string) error {
	if status != "completed" && status != "dismissed" && status != "expired" {
		return locales.Error("errorInvalidOccurrenceStatus")
	}
	o, ok := e.Occurrence(id)
	if !ok {
		return locales.Error("errorOccurrenceNotFound")
	}
	if o.Terminal() {
		return nil
	}
	if err := e.updateOccurrence(id, func(o *Occurrence) error {
		o.Status = status
		o.EndedAt = ptr(e.Now().Unix())
		if status == "completed" {
			o.CompletedAt = ptr(e.Now().Unix())
		}
		return nil
	}); err != nil {
		return err
	}
	delete(e.active, o.ReminderID)
	e.elapsed[o.ReminderID] = 0
	delete(e.snoozed, id)
	e.queue = slices.DeleteFunc(e.queue, func(v string) bool { return v == id })
	if e.currentID == id {
		e.currentID = ""
		e.currentDeadline = 0
	}
	if e.Alert != nil && e.Alert.OccurrenceID == id {
		e.Alert = nil
	}
	return nil
}
func (e *Engine) SnoozeAlert(id string) error {
	o, ok := e.Occurrence(id)
	if !ok || o.Terminal() {
		return locales.Error("errorReminderEnded")
	}
	if err := e.updateOccurrence(id, func(o *Occurrence) error { o.Status = "snoozed"; o.EndedAt = nil; return nil }); err != nil {
		return err
	}
	e.snoozed[id] = 600
	if e.currentID == id {
		e.currentID = ""
		e.currentDeadline = 0
	}
	e.queue = slices.DeleteFunc(e.queue, func(v string) bool { return v == id })
	if e.Alert != nil && e.Alert.OccurrenceID == id {
		e.Alert = nil
	}
	return nil
}
func (e *Engine) DismissVisibleAlert() error {
	if e.Alert == nil {
		return nil
	}
	if e.Alert.OccurrenceID != "" {
		return e.FinishAlert(e.Alert.OccurrenceID, "dismissed")
	}
	e.Alert = nil
	return nil
}
func (e *Engine) cancelReminder(id string) error {
	if occurrence, ok := e.active[id]; ok {
		return e.FinishAlert(occurrence, "dismissed")
	}
	return nil
}
func (e *Engine) tickReminders(now time.Time) error {
	if e.State.Status != "working" {
		return nil
	}
	n := now.Unix()
	if e.currentID != "" && e.currentDeadline <= n {
		return e.FinishAlert(e.currentID, "expired")
	}
	for id, remaining := range e.snoozed {
		remaining--
		if remaining <= 0 {
			delete(e.snoozed, id)
			e.queue = append(e.queue, id)
		} else {
			e.snoozed[id] = remaining
		}
	}
	for _, r := range e.ListReminders() {
		if !r.Enabled || e.active[r.ID] != "" {
			continue
		}
		e.elapsed[r.ID]++
		if e.elapsed[r.ID] < int64(r.IntervalMinutes*60) {
			continue
		}
		o := Occurrence{ID: newID(), ReminderID: r.ID, ReminderTitle: r.Title, RequiresConfirmation: r.RequiresConfirmation, ScheduledAt: n, Status: "pending"}
		key := date(now)
		d, ok := e.reminderDays[key]
		if !ok {
			d = ReminderDay{SchemaVersion: 1, Date: key, Occurrences: []Occurrence{}}
		}
		d.Occurrences = append(slices.Clone(d.Occurrences), o)
		if err := e.Store.Write("reminder-activity/"+key+".json", d); err != nil {
			return err
		}
		e.reminderDays[key] = d
		e.elapsed[r.ID] = 0
		e.active[r.ID] = o.ID
		e.queue = append(e.queue, o.ID)
	}
	if e.currentID == "" && len(e.queue) > 0 && (e.State.RemainingSeconds > 30 || !e.inCurrentSchedule(now, *e.State.RoundEndAt)) {
		id := e.queue[0]
		o, ok := e.Occurrence(id)
		if !ok || o.Terminal() {
			e.queue = e.queue[1:]
			return nil
		}
		if err := e.updateOccurrence(id, func(o *Occurrence) error {
			o.Status = "shown"
			if o.FirstShownAt == nil {
				o.FirstShownAt = ptr(n)
			}
			o.DeliveryCount++
			return nil
		}); err != nil {
			return err
		}
		e.queue = e.queue[1:]
		e.currentID = id
		timeout := int64(5)
		if o.RequiresConfirmation {
			timeout = 15
		}
		e.currentDeadline = n + timeout
		alert := &Alert{Kind: "reminder", OccurrenceID: id, Message: o.ReminderTitle, RequiresConfirmation: o.RequiresConfirmation, Deadline: e.currentDeadline, Icon: "bell"}
		for _, r := range e.reminders.Reminders {
			if r.ID == o.ReminderID {
				if strings.TrimSpace(r.Content) != "" {
					alert.Message = r.Content
				}
				alert.Icon = r.DisplayIcon()
				break
			}
		}
		e.Alert = alert
	}
	return nil
}
