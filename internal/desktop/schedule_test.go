package desktop

import (
	"reflect"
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
	must(t, a.flushSettings())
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
	must(t, a.flushSettings())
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
	must(t, a.flushSettings())
	e, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	must(t, err)
	want := core.ActiveSchedule{Enabled: true, Weekdays: [7]bool{5: true}, StartMinute: 22*60 + 30, EndMinute: 6*60 + 15}
	if !reflect.DeepEqual(e.Settings.ActiveSchedule, want) {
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
			must(t, a.Engine.UpdateSettings(s))
			must(t, a.Engine.Tick())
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

func TestMultiplePeriodsEditor(t *testing.T) {
	for _, lang := range []string{"en", "zh-CN"} {
		t.Run(lang, func(t *testing.T) {
			a := testApp(t)
			a.page = "settings"
			s := a.settingsDraft
			s.Language = lang
			s.ActiveSchedule.Enabled = true
			s.ActiveSchedule.EndMinute = 12 * 60
			a.changeSettings(s)
			must(t, a.flushSettings())
			m := a.messages()
			tt := ui.NewTester(a.view, 680, 520)
			tt.SetLocale(lang)
			click(t, tt, m.AddPeriod())
			must(t, a.flushSettings())
			want := core.TimeRange{StartMinute: 13 * 60, EndMinute: 15 * 60}
			if !reflect.DeepEqual(a.Engine.Settings.ActiveSchedule.AdditionalPeriods, []core.TimeRange{want}) {
				t.Fatal(a.Engine.Settings)
			}
			if lang == "en" {
				tt.SetRegion(i18n.Region{Locale: "en-GB", HourCycle: 24})
				input, ok := tt.AccessByRole(ui.RoleStepper, m.ScheduleStart()+" 2 hours")
				if !ok {
					t.Fatal(tt.Texts())
				}
				tt.ClickAt(input.Bounds.X+5, input.Bounds.Y+5)
				tt.Key(0, ui.KeyDown)
				tt.Key(0, ui.KeyDown)
				if !tt.HasText(m.ValidationScheduleOverlap()) || a.settingsDirty {
					t.Fatal("overlap reached save", tt.Texts())
				}
				tt.Key(0, ui.KeyUp)
				if tt.HasText(m.ValidationScheduleOverlap()) || !a.settingsDirty {
					t.Fatal("adjacent periods not accepted")
				}
				must(t, a.flushSettings())
				want.StartMinute = 12 * 60
			}
			click(t, tt, m.RemovePeriod(1))
			must(t, a.flushSettings())
			reopened, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
			must(t, err)
			if !reflect.DeepEqual(reopened.Settings.ActiveSchedule.Periods(), []core.TimeRange{want}) || tt.HasText(m.RemovePeriod(1)) {
				t.Fatal(reopened.Settings.ActiveSchedule)
			}
		})
	}
}

func TestSmartPauseSwitchAndStatus(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.settingsView, 600, 1300)
	click(t, tt, a.messages().SmartPause())
	must(t, a.flushSettings())
	reopened, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	must(t, err)
	if !reopened.Settings.SmartPauseEnabled {
		t.Fatal("smart pause not persisted")
	}
	must(t, a.tick(2*time.Minute))
	status := a.messages().IdlePaused()
	if !ui.NewTester(a.homeView, 480, 520).HasText(status) || a.buildTrayMenu().Items()[0].Label != status {
		t.Fatal(a.Engine.State)
	}
	click(t, tt, a.messages().SmartPause())
	must(t, a.flushSettings())
	if a.Engine.State.Status != "working" {
		t.Fatal(a.Engine.State)
	}
}
