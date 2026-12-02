package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
	"qingxi-mygo/locales"
)

type scheduleEditor struct {
	weekdays   [7]bool
	start, end time.Time
}

func (a *App) scheduleSettings(c *ui.Context) {
	m := a.messages()
	schedule := a.settingsDraft.ActiveSchedule
	enabled := schedule.Enabled
	a.toggle(c, "active-schedule", m.ActiveSchedule(), &enabled, func() {
		s := a.settingsDraft
		s.ActiveSchedule.Enabled = enabled
		a.scheduleDraft = nil
		a.changeSettings(s)
	})
	if !enabled {
		return
	}
	if a.scheduleDraft == nil {
		a.scheduleDraft = &scheduleEditor{
			weekdays: schedule.Weekdays,
			start:    time.Time{}.Add(time.Duration(schedule.StartMinute) * time.Minute),
			end:      time.Time{}.Add(time.Duration(schedule.EndMinute) * time.Minute),
		}
	}
	draft := a.scheduleDraft
	a.field(c, m.ScheduleDays(), func() {
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			for i, label := range [...]string{m.ScheduleMonday(), m.ScheduleTuesday(), m.ScheduleWednesday(), m.ScheduleThursday(), m.ScheduleFriday(), m.ScheduleSaturday(), m.ScheduleSunday()} {
				ui.Checkbox(c.Key(i), &draft.weekdays[i], label).OnChange(a.changeSchedule)
			}
		})
	})
	ui.Row(c).FillWidth().Gap(16).Wrap().Children(func() {
		for _, field := range [...]struct {
			key, label string
			value      *time.Time
		}{
			{"schedule-start", m.ScheduleStart(), &draft.start},
			{"schedule-end", m.ScheduleEnd(), &draft.end},
		} {
			ui.Row(c.Key(field.key)).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, field.label)
				ui.TimeInput(c.Key("time"), field.value).Label(field.label).OnChange(a.changeSchedule)
			})
		}
	})
	candidate := draft.schedule()
	if err := candidate.Validate(); err != nil {
		ui.Text(c, locales.ErrorText(a.Engine.Locale(), err)).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
	} else if candidate.StartMinute > candidate.EndMinute {
		ui.Text(c, m.ScheduleEndsNextDay()).TextColor(c.Theme().TextMuted)
	}
}

func (a *App) changeSchedule() {
	s := a.settingsDraft
	schedule := a.scheduleDraft.schedule()
	if schedule.Validate() != nil {
		// Each typed digit can change the control. Keep an invalid edit from
		// saving a value that the user only passed through while typing.
		schedule = a.Engine.Settings.ActiveSchedule
		schedule.Enabled = s.ActiveSchedule.Enabled
	}
	if s.ActiveSchedule == schedule {
		a.requestSync()
		return
	}
	s.ActiveSchedule = schedule
	if s == a.Engine.Settings {
		a.settingsDraft = s
		a.settingsDirty = false
		a.saveStatus = ""
		a.requestSync()
		return
	}
	a.changeSettings(s)
}

func (d *scheduleEditor) schedule() core.ActiveSchedule {
	return core.ActiveSchedule{
		Enabled: true, Weekdays: d.weekdays,
		StartMinute: d.start.Hour()*60 + d.start.Minute(),
		EndMinute:   d.end.Hour()*60 + d.end.Minute(),
	}
}
