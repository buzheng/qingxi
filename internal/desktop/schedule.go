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
	t := c.Theme()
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
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			for i, label := range [...]string{
				m.ScheduleMonday(), m.ScheduleTuesday(), m.ScheduleWednesday(),
				m.ScheduleThursday(), m.ScheduleFriday(), m.ScheduleSaturday(), m.ScheduleSunday(),
			} {
				idx := i
				on := draft.weekdays[idx]
				pill := ui.ButtonBase(c.Key(idx)).MinWidth(38).Height(30).Padding(0, 10).Radius(999).Center().
					Role(ui.RoleCheckBox).Checked(on).Label(label).Tooltip(label).
					OnClick(func() {
						draft.weekdays[idx] = !draft.weekdays[idx]
						a.changeSchedule()
					})
				textColor := t.TextMuted
				switch {
				case on:
					pill.Background(t.Accent).Border(1, t.Accent)
					textColor = t.AccentText
				case pill.Pressed():
					pill.Background(t.SurfacePressed).Border(1, t.Border)
					textColor = t.Text
				case pill.Hovered():
					pill.Background(t.SurfaceHover).Border(1, t.Border)
					textColor = t.Text
				default:
					pill.Background(t.Surface).Border(1, t.Border.Alpha(.85))
				}
				pill.Children(func() {
					txt := ui.Text(c, label).FontSize(12).TextColor(textColor).MaxLines(1)
					if on {
						txt.FontWeight(600)
					}
				})
			}
		})
	})
	candidate := draft.schedule()
	ui.Field(c.Key("schedule-start"), m.ScheduleStart(), func() {
		ui.Row(c).Children(func() {
			ui.TimeInput(c.Key("time"), &draft.start).Label(m.ScheduleStart()).OnChange(a.changeSchedule)
		})
	}).FillWidth()
	ui.Field(c.Key("schedule-end"), m.ScheduleEnd(), func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.TimeInput(c.Key("time"), &draft.end).Label(m.ScheduleEnd()).OnChange(a.changeSchedule)
			if candidate.Validate() == nil && candidate.StartMinute > candidate.EndMinute {
				ui.Box(c).Padding(3, 9).Radius(999).Background(t.Accent.Alpha(.12)).Border(1, t.Accent.Alpha(.25)).Children(func() {
					ui.Text(c, m.ScheduleEndsNextDay()).FontSize(11.5).FontWeight(500).TextColor(t.Accent).MaxLines(1)
				})
			}
		})
	}).FillWidth()
	if err := candidate.Validate(); err != nil {
		ui.Text(c, locales.ErrorText(a.Engine.Locale(), err)).FontSize(12.5).TextColor(t.Danger).Role(ui.RoleAlert)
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
