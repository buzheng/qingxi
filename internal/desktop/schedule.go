package desktop

import (
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
	"qingxi-mygo/locales"
)

type scheduleEditor struct {
	weekdays [7]bool
	periods  []*periodEditor
	nextID   int
}

type periodEditor struct {
	id         int
	start, end time.Time
}

func (d *scheduleEditor) appendPeriod(p core.TimeRange) {
	d.nextID++
	d.periods = append(d.periods, &periodEditor{id: d.nextID,
		start: time.Time{}.Add(time.Duration(p.StartMinute) * time.Minute),
		end:   time.Time{}.Add(time.Duration(p.EndMinute) * time.Minute),
	})
}

func (a *App) scheduleSettings(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	schedule := a.settingsDraft.ActiveSchedule
	enabled := schedule.Enabled
	toggle(c, "active-schedule", m.ActiveSchedule(), &enabled, func() {
		s := a.settingsDraft
		s.ActiveSchedule.Enabled = enabled
		a.scheduleDraft = nil
		a.changeSettings(s)
	})
	if !enabled {
		return
	}
	if a.scheduleDraft == nil {
		a.scheduleDraft = &scheduleEditor{weekdays: schedule.Weekdays}
		for _, p := range schedule.Periods() {
			a.scheduleDraft.appendPeriod(p)
		}
	}
	draft := a.scheduleDraft
	field(c, m.ScheduleDays(), func() {
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			for idx, label := range [...]string{
				m.ScheduleMonday(), m.ScheduleTuesday(), m.ScheduleWednesday(),
				m.ScheduleThursday(), m.ScheduleFriday(), m.ScheduleSaturday(), m.ScheduleSunday(),
			} {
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
	err := candidate.Validate()
	for i, p := range draft.periods {
		key := "period-" + strconv.Itoa(p.id)
		startLabel, endLabel := m.ScheduleStart(), m.ScheduleEnd()
		if len(draft.periods) > 1 {
			suffix := " " + strconv.Itoa(i+1)
			startLabel += suffix
			endLabel += suffix
		}
		start := func() {
			ui.TimeInput(c.Key(key+"-start"), &p.start).Label(startLabel).OnChange(a.changeSchedule)
		}
		end := func() {
			ui.TimeInput(c.Key(key+"-end"), &p.end).Label(endLabel).OnChange(a.changeSchedule)
			if p.start.After(p.end) {
				ui.Text(c, m.ScheduleEndsNextDay()).FontSize(11.5).FontWeight(500).TextColor(t.Accent)
			}
		}
		if len(draft.periods) == 1 {
			field(c.Key("schedule-start"), startLabel, func() { ui.Row(c).Children(start) })
			field(c.Key("schedule-end"), endLabel, func() { ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(end) })
			continue
		}
		label := ""
		if i == 0 {
			label = m.SchedulePeriods()
		}
		field(c.Key(key), label, func() {
			ui.Row(c).FillWidth().MaxWidth(368).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					start()
					ui.Text(c, "–").TextColor(t.TextMuted)
					end()
				})
				iconButton(c, key+"-remove", "close", m.RemovePeriod(i+1), false).Size(28, 28).OnClick(func() {
					draft.periods = slices.Delete(draft.periods, i, i+1)
					a.changeSchedule()
				})
			})
		})
	}
	field(c.Key("add-period"), "", func() {
		ui.Row(c).Children(func() {
			pillButton(c, m.AddPeriod()).Disabled(err != nil).OnClick(func() {
				draft.appendPeriod(candidate.NextPeriod())
				a.changeSchedule()
			})
		})
	})
	if err != nil {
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
	if reflect.DeepEqual(s.ActiveSchedule, schedule) {
		a.requestSync()
		return
	}
	s.ActiveSchedule = schedule
	if reflect.DeepEqual(s, a.Engine.Settings) {
		a.settingsDraft = s
		a.settingsDirty = false
		a.saveStatus = ""
		a.requestSync()
		return
	}
	a.changeSettings(s)
}

func (d *scheduleEditor) schedule() core.ActiveSchedule {
	s := core.ActiveSchedule{Enabled: true, Weekdays: d.weekdays}
	for i, p := range d.periods {
		start, end := p.start.Hour()*60+p.start.Minute(), p.end.Hour()*60+p.end.Minute()
		if i == 0 {
			s.StartMinute, s.EndMinute = start, end
		} else {
			s.AdditionalPeriods = append(s.AdditionalPeriods, core.TimeRange{StartMinute: start, EndMinute: end})
		}
	}
	return s
}
