package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

func TestActiveScheduleEditor(t *testing.T) {
	a := testApp(t)
	m := a.messages()
	tt := ui.NewTester(a.settingsView, 480, 1000)
	tt.SetRegion(i18n.Region{Locale: "en-GB", HourCycle: 24})
	if tt.HasText(m.ScheduleStart()) {
		t.Fatal("schedule fields are visible while disabled")
	}
	click(t, tt, m.ActiveSchedule())
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	if s := a.Engine.Settings.ActiveSchedule; !s.Enabled || s.StartMinute != 9*60 || s.EndMinute != 18*60 {
		t.Fatal(s)
	}

	hourSegment := func(label string) ui.Rect {
		t.Helper()
		field, ok := tt.AccessByRole(ui.RoleStepper, label+" hours")
		if !ok {
			t.Fatalf("time input %q missing", label)
		}
		return field.Bounds
	}
	var columnX []float32
	for _, label := range []string{m.ScheduleStart(), m.ScheduleEnd()} {
		row, ok := tt.Find(label)
		hour := hourSegment(label)
		middle := hour.Y + hour.H/2
		if !ok || hour.X <= row.X || middle < row.Y || middle > row.Y+row.H {
			t.Fatalf("time input must sit beside its label: %q, label=%+v, hours=%+v", label, row, hour)
		}
		columnX = append(columnX, hour.X)
	}
	if columnX[0] != columnX[1] {
		t.Fatalf("start and end time inputs must share the form's control column: %v", columnX)
	}
	focusHours := func(label string) {
		hour := hourSegment(label)
		tt.ClickAt(hour.X+hour.W/2, hour.Y+hour.H/2)
	}
	focusHours(m.ScheduleEnd())
	tt.Key(0, ui.Key0)
	if !a.settingsDirty {
		t.Fatal("the first digit did not stage a valid time")
	}
	tt.Key(0, ui.Key9)
	if !tt.HasText(m.ValidationScheduleDifferentTimes()) || a.settingsDirty || a.settingsDraft.ActiveSchedule.EndMinute != 18*60 {
		t.Fatalf("equal times should stay in the editor: %q", tt.Texts())
	}
	focusHours(m.ScheduleStart())
	for _, key := range []ui.Key{ui.Key2, ui.Key2, ui.Key3, ui.Key0} {
		tt.Key(0, key)
	}
	focusHours(m.ScheduleEnd())
	for _, key := range []ui.Key{ui.Key0, ui.Key6, ui.Key1, ui.Key4, ui.KeyUp} {
		tt.Key(0, key)
	}
	if !tt.HasText(m.ScheduleEndsNextDay()) || !a.settingsDirty {
		t.Fatalf("valid overnight time should save: %q", tt.Texts())
	}
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	tt.SetRegion(i18n.Region{Locale: "en-US", HourCycle: 12})
	if period, ok := tt.AccessByRole(ui.RoleStepper, m.ScheduleStart()+" AM/PM"); !ok || period.Value != "PM" {
		t.Fatalf("start time does not follow the regional hour format: %+v", period)
	}
	for _, label := range []string{m.ScheduleMonday(), m.ScheduleTuesday(), m.ScheduleWednesday(), m.ScheduleThursday(), m.ScheduleFriday()} {
		click(t, tt, label)
	}
	if !tt.HasText(m.ValidationScheduleDays()) || a.settingsDraft.ActiveSchedule.Weekdays == [7]bool{} {
		t.Fatalf("empty days should stay in the editor: %q", tt.Texts())
	}
	click(t, tt, m.ScheduleSaturday())
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	e, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil {
		t.Fatal(err)
	}
	want := core.ActiveSchedule{Enabled: true, Weekdays: [7]bool{5: true}, StartMinute: 22*60 + 30, EndMinute: 6*60 + 15}
	if e.Settings.ActiveSchedule != want {
		t.Fatal(e.Settings.ActiveSchedule)
	}
}

func TestOutsideActiveHoursHomeAndTray(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			n := time.Date(2026, 12, 4, 18, 0, 0, 0, time.Local)
			a.Engine.Now = func() time.Time { return n }
			s := a.Engine.Settings
			s.ActiveSchedule.Enabled = true
			s.Language = language
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			if err := a.Engine.Tick(); err != nil {
				t.Fatal(err)
			}
			m := a.messages()
			tt := ui.NewTester(a.homeView, 480, 520)
			if !tt.HasText(m.OutsideSchedule()) || tt.HasText("00:00") || tt.HasText(m.RestartTimer()) {
				t.Fatal(tt.Texts())
			}
			items := a.buildTrayMenu().Items()
			if items[0].Label != m.OutsideSchedule() || items[2].Disabled || !items[3].Disabled || !items[4].Disabled || !items[5].Disabled {
				t.Fatal("tray menu does not reflect the inactive schedule")
			}
			click(t, tt, m.RestNow())
			if !a.Engine.HasRest() || a.Engine.CanPostponeActiveRest() {
				t.Fatal(a.Engine.State)
			}
		})
	}
}
