package core

import (
	"qingxi-mygo/locales"
	"slices"
	"strings"
	"time"
)

func (e *Engine) findOccurrence(id string) (ReminderDay, int) {
	for _, d := range e.reminderDays {
		for i, o := range d.Occurrences {
			if o.ID == id {
				return d, i
			}
		}
	}
	return ReminderDay{}, -1
}
func (e *Engine) Occurrence(id string) (Occurrence, bool) {
	d, i := e.findOccurrence(id)
	if i < 0 {
		return Occurrence{}, false
	}
	return d.Occurrences[i], true
}
func (e *Engine) saveOccurrence(d ReminderDay, i int, o Occurrence) error {
	d.Occurrences = replaceOrAppend(d.Occurrences, i, o)
	if err := e.Store.Write("reminder-activity/"+d.Date+".json", d); err != nil {
		return err
	}
	e.reminderDays[d.Date] = d
	return nil
}
func (e *Engine) FinishAlert(id, status string) error {
	if status != "completed" && status != "dismissed" && status != "expired" {
		return locales.Error("errorInvalidOccurrenceStatus")
	}
	return e.resolveAlert(id, status)
}
func (e *Engine) SnoozeAlert(id string) error {
	return e.resolveAlert(id, "snoozed")
}
func (e *Engine) resolveAlert(id, status string) error {
	d, i := e.findOccurrence(id)
	if i < 0 || d.Occurrences[i].Terminal() {
		if status == "snoozed" {
			return locales.Error("errorReminderEnded")
		}
		if i < 0 {
			return locales.Error("errorOccurrenceNotFound")
		}
		return nil
	}
	o := d.Occurrences[i]
	o.Status = status
	if status == "snoozed" {
		o.EndedAt = nil
	} else {
		o.EndedAt = ptr(e.Now().Unix())
		if status == "completed" {
			o.CompletedAt = o.EndedAt
		}
	}
	if err := e.saveOccurrence(d, i, o); err != nil {
		return err
	}
	if status == "snoozed" {
		e.snoozed[id] = 600
	} else {
		delete(e.active, o.ReminderID)
		e.elapsed[o.ReminderID] = 0
		delete(e.snoozed, id)
	}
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
func (e *Engine) tickReminders(now time.Time) error {
	n := now.Unix()
	if e.currentID != "" && e.currentDeadline <= n {
		return e.FinishAlert(e.currentID, "expired")
	}
	if e.State.Status != "working" {
		return nil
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
			d = ReminderDay{SchemaVersion: 1, Date: key}
		}
		if err := e.saveOccurrence(d, -1, o); err != nil {
			return err
		}
		e.elapsed[r.ID] = 0
		e.active[r.ID] = o.ID
		e.queue = append(e.queue, o.ID)
	}
	if e.currentID == "" && len(e.queue) > 0 && (e.State.RemainingSeconds > 30 || !e.inCurrentSchedule(now, *e.State.RoundEndAt)) {
		id := e.queue[0]
		d, i := e.findOccurrence(id)
		if i < 0 || d.Occurrences[i].Terminal() {
			e.queue = e.queue[1:]
			return nil
		}
		o := d.Occurrences[i]
		o.Status = "shown"
		if o.FirstShownAt == nil {
			o.FirstShownAt = ptr(n)
		}
		o.DeliveryCount++
		if err := e.saveOccurrence(d, i, o); err != nil {
			return err
		}
		e.queue = e.queue[1:]
		e.currentID = id
		timeout := int64(5)
		if o.RequiresConfirmation {
			timeout = 15
		}
		e.currentDeadline = n + timeout
		alert := &Alert{Kind: "reminder", OccurrenceID: id, Message: o.ReminderTitle, RequiresConfirmation: o.RequiresConfirmation, Deadline: time.Unix(e.currentDeadline, 0), Icon: "bell"}
		if index := e.reminderIndex(o.ReminderID); index >= 0 {
			r := e.reminders.Reminders[index]
			if strings.TrimSpace(r.Content) != "" {
				alert.Message = r.Content
			}
			alert.Icon = r.DisplayIcon()
		}
		e.Alert = alert
	}
	return nil
}
