package desktop

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
	"qingxi-mygo/locales"
)

func testApp(t *testing.T) *App {
	t.Helper()
	e, err := core.Open(t.TempDir(), func() time.Time { return time.Date(2026, 10, 25, 12, 0, 0, 0, time.Local) }, "en")
	if err != nil {
		t.Fatal(err)
	}
	if err = e.StartWork(); err != nil {
		t.Fatal(err)
	}
	return &App{Engine: e, page: "home", days: 1, settingsDraft: e.Settings}
}
func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v; texts: %q", label, err, tt.Texts())
	}
}
func TestNavigationPauseAndResume(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.view, 820, 680)
	if !tt.HasText("50:00") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "Home")
	tt.Key(0, ui.KeyDown)
	if a.page != "activity" {
		t.Fatal("sidebar keyboard navigation did not open activity")
	}
	tt.Key(0, ui.KeyEnd)
	if a.page != "settings" {
		t.Fatal("sidebar End did not open settings")
	}
	tt.Key(0, ui.KeyHome)
	if a.page != "home" {
		t.Fatal("sidebar Home did not return home")
	}
	remaining := a.Engine.State.RemainingSeconds
	click(t, tt, "Pause breaks")
	if a.Engine.State.Status != "paused" || a.Engine.State.PauseUntil != nil || a.Engine.State.RemainingSeconds != remaining {
		t.Fatal("one-click pause did not preserve countdown", a.Engine.State)
	}
	click(t, tt, "Resume timer")
	if a.Engine.State.Status != "working" {
		t.Fatal(a.Engine.State)
	}
	click(t, tt, "Pause for")
	if err := tt.ChooseMenuItem("Indefinitely"); err != nil {
		t.Fatal(err)
	}
	if a.Engine.State.Status != "paused" {
		t.Fatal(a.Engine.State)
	}
	click(t, tt, "Resume timer")
	if a.Engine.State.Status != "working" {
		t.Fatal(a.Engine.State)
	}
	click(t, tt, "Statistics")
	if !tt.HasText("Break statistics") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "Last 7 days")
	if a.days != 7 {
		t.Fatal(a.days)
	}
	click(t, tt, "Settings")
	if !tt.HasText("Work interval") {
		t.Fatal(tt.Texts())
	}
}

func TestSelectedSidebarColorDoesNotDependOnFocus(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := testApp(t)
		tt := ui.NewTester(a.view, 820, 900)
		tt.SetDark(dark)
		click(t, tt, "Settings")
		selected, ok := tt.Find("Settings")
		if !ok {
			t.Fatal("settings navigation item not found")
		}
		x, y := int(selected.X+selected.W-8), int(selected.Y+selected.H/2)
		focused := tt.Image().RGBAAt(x, y)
		click(t, tt, "Sound")
		unfocused := tt.Image().RGBAAt(x, y)
		if focused != unfocused {
			t.Fatalf("dark=%v: selected background changed with focus: %v -> %v", dark, focused, unfocused)
		}
	}
}
func TestPresetIconCustomizationPersistsAndReachesAlert(t *testing.T) {
	for _, tc := range []struct {
		index       int
		label, icon string
	}{
		{0, "Bell", "bell"},
		{1, "Standing", "personStanding"},
	} {
		t.Run(tc.icon, func(t *testing.T) {
			a := testApp(t)
			r := a.Engine.ListReminders()[tc.index]
			if r.DisplayIcon() != *r.PresetKind {
				t.Fatal("legacy preset lost its default icon")
			}
			tt := ui.NewTester(a.view, 680, 520)
			click(t, tt, "Reminders")
			click(t, tt, "Edit "+r.Title)
			click(t, tt, tc.label)
			click(t, tt, "Save")
			if a.page != "reminders" {
				t.Fatal("preset could not be saved", tt.Texts())
			}
			e, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
			if err != nil {
				t.Fatal(err)
			}
			r = e.ListReminders()[tc.index]
			if r.DisplayIcon() != tc.icon || r.PresetKind == nil {
				t.Fatal("preset icon did not persist", r)
			}
			r.Enabled = true
			r.IntervalMinutes = 1
			if _, err = e.SaveReminder(r); err != nil {
				t.Fatal(err)
			}
			if err = e.StartWork(); err != nil {
				t.Fatal(err)
			}
			for range 60 {
				if err = e.Tick(); err != nil {
					t.Fatal(err)
				}
			}
			if e.Alert == nil || e.Alert.Icon != tc.icon {
				t.Fatal("alert did not use the customized icon", e.Alert)
			}
		})
	}
}

func TestEditorPersistsAndDeleteRequiresConfirmation(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.view, 680, 520)
	click(t, tt, "Reminders")
	click(t, tt, "Add reminder")
	click(t, tt, "Save")
	if len(a.Engine.ListReminders()) != 2 {
		t.Fatal("empty reminder was saved")
	}
	click(t, tt, "Standing")
	click(t, tt, "Title")
	tt.Type("Walk away")
	click(t, tt, "Save")
	if a.page != "reminders" {
		t.Fatalf("did not save: draft=%+v texts=%q", a.draft, tt.Texts())
	}
	if len(a.Engine.ListReminders()) != 3 {
		t.Fatal(a.Engine.ListReminders())
	}
	for _, r := range a.Engine.ListReminders() {
		if r.Title == "Walk away" && r.IconKey != "personStanding" {
			t.Fatal("icon selection not saved")
		}
	}
	click(t, tt, "Edit Walk away")
	click(t, tt, "Delete reminder")
	if !a.askDelete || len(a.Engine.ListReminders()) != 3 {
		t.Fatal("deleted without confirmation")
	}
	click(t, tt, "Cancel")
	if len(a.Engine.ListReminders()) != 3 {
		t.Fatal("cancel deleted")
	}
	click(t, tt, "Delete reminder")
	click(t, tt, "Delete")
	if len(a.Engine.ListReminders()) != 2 {
		t.Fatal("not deleted")
	}
	again, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(again.ListReminders()) != 2 {
		t.Fatal("deletion not persisted")
	}
}
func TestStrictBreakEmergencyModal(t *testing.T) {
	a := testApp(t)
	s := a.Engine.Settings
	s.RestPolicy = "forced"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.restView, 1000, 700)
	if tt.HasText("Skip break") || tt.HasText("Postpone 5 min") {
		t.Fatal("strict break has skip or postpone action")
	}
	click(t, tt, "Emergency exit")
	click(t, tt, "Keep resting")
	if !a.Engine.HasRest() {
		t.Fatal("cancel ended break")
	}
	click(t, tt, "Emergency exit")
	click(t, tt, "End break")
	if a.Engine.HasRest() || a.Engine.Summary(1).InterruptedCount != 1 {
		t.Fatal(a.Engine.State)
	}
}
func TestRestViewPostponesBreak(t *testing.T) {
	a := testApp(t)
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.restView, 680, 520)
	click(t, tt, "Postpone 5 min")
	if a.Engine.State.Status != "working" || a.Engine.State.RemainingSeconds != 300 || a.Engine.Summary(1).InterruptedCount != 1 {
		t.Fatal("postpone action did not defer the break", a.Engine.State)
	}
}
func TestChineseAndKeyboardModalCancel(t *testing.T) {
	a := testApp(t)
	s := a.Engine.Settings
	s.Language = "zh-CN"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 820, 680)
	if !tt.HasText("首页") || !tt.HasText("立即休息") {
		t.Fatal(tt.Texts())
	}
	a.page = "editor"
	a.draft = a.Engine.ListReminders()[0]
	a.intervalMinutes = 10
	tt.Frame()
	click(t, tt, "删除提醒")
	tt.Key(0, ui.KeyEscape)
	if a.askDelete || len(a.Engine.ListReminders()) != 2 {
		t.Fatal("Escape did not cancel")
	}
}
func TestSettingsAndAlertActions(t *testing.T) {
	a := testApp(t)
	a.page = "settings"
	tt := ui.NewTester(a.view, 680, 520)
	click(t, tt, "Sound")
	if !a.settingsDirty || a.settingsDraft.SoundEnabled {
		t.Fatal("switch not bound")
	}
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	again, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil || again.Settings.SoundEnabled {
		t.Fatal("setting not persisted", err)
	}
	a.Engine.Alert = &core.Alert{Kind: "pre-rest", Message: "Break soon", Icon: "monitorOff"}
	at := ui.NewTester(a.alertView, 460, 96)
	if !at.HasText("Break in 30 seconds") {
		t.Fatal(at.Texts())
	}
	click(t, at, "Close")
	if a.Engine.Alert != nil {
		t.Fatal("alert did not close")
	}
}

func TestSettingsSectionsGroupGeneralAndUpdates(t *testing.T) {
	a := testApp(t)
	m := a.messages()
	tt := ui.NewTester(a.settingsView, 680, 1400)
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q: %v", label, tt.Texts())
		}
		return r
	}
	general, language, autostart := find(m.General()), find(m.Language()), find(m.LaunchAtLogin())
	about, version, check, autoCheck := find(m.AboutAndUpdates()), find(m.CurrentVersion()), find(m.CheckForUpdates()), find(m.AutoCheckUpdates())
	if !(general.Y < language.Y && language.Y < autostart.Y && autostart.Y < about.Y && about.Y < version.Y && version.Y < autoCheck.Y) {
		t.Fatalf("settings sections out of order: general=%v language=%v autostart=%v about=%v version=%v autoCheck=%v", general, language, autostart, about, version, autoCheck)
	}
	if check.X <= version.X || math.Abs(float64(check.Y+check.H/2-version.Y-version.H/2)) > 16 || check.W > 300 {
		t.Fatalf("check for updates must be a compact button beside the version: version=%v check=%v", version, check)
	}
}

func TestSettingsStatusDoesNotMoveControlsAndWorkIntervalSteps(t *testing.T) {
	a := testApp(t)
	a.page = "settings"
	tt := ui.NewTester(a.view, 680, 900)
	before, ok := tt.Find("Work interval")
	if !ok {
		t.Fatal("work interval not found")
	}
	click(t, tt, "Sound")
	for _, status := range []string{"saving", "saved", "failed"} {
		a.saveStatus = status
		tt.Frame()
		after, ok := tt.Find("Work interval")
		if !ok || after.Y != before.Y {
			t.Fatalf("work interval moved for %s: before=%v after=%v", status, before, after)
		}
	}
	tt.ClickAt(before.X+50, before.Y+before.H-10)
	value := a.settingsDraft.WorkMinutes
	tt.Key(0, ui.KeyRight)
	if a.settingsDraft.WorkMinutes != value+1 {
		t.Fatalf("work interval keyboard step: got %d after %d", a.settingsDraft.WorkMinutes, value)
	}
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	again, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil || again.Settings.WorkMinutes != value+1 {
		t.Fatalf("work interval not persisted: got %v, error %v", again, err)
	}
}

func TestStrictBreakHelpFollowsSwitch(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			s := a.Engine.Settings
			s.Language = language
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			a.settingsDraft = s
			tt := ui.NewTester(a.settingsView, 440, 800)
			tt.SetLocale(language)
			strict, ok := tt.Find(a.messages().StrictBreaks())
			if !ok {
				t.Fatal("missing strict break control")
			}
			help, ok := tt.Find(a.messages().StrictBreakHelp())
			if !ok || help.X <= strict.X || help.X+help.W > 440 {
				t.Fatalf("help not beside switch: %+v", help)
			}
			sound, ok := tt.Find(a.messages().Sound())
			if !ok || help.Y >= sound.Y {
				t.Fatalf("help not associated with strict break: %+v", help)
			}
			if tt.HasText("Manage reminders") || tt.HasText("管理提醒") {
				t.Fatal("redundant reminders button is visible")
			}
			click(t, tt, a.messages().StrictBreaks())
			if a.settingsDraft.RestPolicy != "forced" {
				t.Fatal("strict break switch did not update")
			}
		})
	}
}

func TestRestBackgroundColorSetting(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.settingsView, 520, 900)
	reset, ok := tt.Find("Reset color")
	if !ok {
		t.Fatal("missing reset button")
	}
	tt.ClickAt(reset.X-30, reset.Y+reset.H/2)
	click(t, tt, "Green")
	if a.settingsDraft.RestBackgroundColor != "#22c55e" || !a.settingsDirty {
		t.Fatalf("color selection not saved to draft: %+v", a.settingsDraft)
	}
	if !tt.HasText("Hex") {
		t.Fatal("color picker closed while saving the selected color")
	}
	click(t, tt, "Hex")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12345680")
	if a.settingsDraft.RestBackgroundColor != "#123456" {
		t.Fatalf("custom color must ignore alpha: %q", a.settingsDraft.RestBackgroundColor)
	}
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Hex") {
		t.Fatal("color picker closed after saving")
	}
	reopened, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil || reopened.Settings.RestBackgroundColor != "#123456" {
		t.Fatalf("color not persisted: %+v %v", reopened, err)
	}
	tt.Key(0, ui.KeyEscape)
	click(t, tt, "Reset color")
	if a.settingsDraft.RestBackgroundColor != core.DefaultRestBackgroundColor {
		t.Fatalf("reset color: %q", a.settingsDraft.RestBackgroundColor)
	}
}

func TestRestBackgroundRendering(t *testing.T) {
	for _, tc := range []struct {
		background string
		text       ui.Color
	}{{"#000000", ui.Hex("#ffffff")}, {"#ffffff", ui.Hex("#000000")}, {"#808080", ui.Hex("#000000")}, {"#1e2c28", ui.Hex("#ffffff")}} {
		t.Run(tc.background, func(t *testing.T) {
			a := testApp(t)
			s := a.Engine.Settings
			s.RestBackgroundColor = tc.background
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			if err := a.Engine.StartRest("manual"); err != nil {
				t.Fatal(err)
			}
			if theme := restTheme(ui.Hex(tc.background)); theme.Text != tc.text {
				t.Fatalf("text color: %+v", theme.Text)
			}
			image := ui.Render(a.restView, 680, 520, 1)
			pixel := image.RGBAAt(0, 0)
			color := ui.Hex(tc.background)
			if pixel.R != color.R || pixel.G != color.G || pixel.B != color.B {
				t.Fatalf("background: %+v", pixel)
			}
			tt := ui.NewTester(a.restView, 680, 520)
			click(t, tt, "Skip break")
			if a.Engine.HasRest() {
				t.Fatal("skip did not end break")
			}
		})
	}
}

func TestRestMessagesEditorAndViews(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.settingsView, 520, 1000)
	click(t, tt, "Break messages")
	tt.Type("First message")
	tt.Type("\nSecond message")
	if a.settingsDraft.RestMessages != "First message\nSecond message" {
		t.Fatalf("edited messages: %q", a.settingsDraft.RestMessages)
	}
	if err := a.startRest(); err != nil {
		t.Fatal(err)
	}
	selected := a.Engine.RestMessage()
	if selected != "First message" && selected != "Second message" {
		t.Fatalf("unexpected message %q", selected)
	}
	for range 2 {
		view := ui.NewTester(a.restView, 680, 520)
		if !view.HasText(selected) {
			t.Fatalf("rest view missing %q: %v", selected, view.Texts())
		}
		view.Frame()
		if !view.HasText(selected) {
			t.Fatal("message changed after redraw")
		}
	}
}

func TestRestBackgroundSettingCompactLayout(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			s := a.Engine.Settings
			s.Language = language
			s.RestBackgroundColor = "#abcdef"
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			a.settingsDraft = s
			a.page = "settings"
			tt := ui.NewTester(a.view, 680, 520)
			tt.SetLocale(language)
			tt.Scroll(500, 400, 0, 400)
			label := a.messages().ResetRestBackgroundColor()
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > 680 || r.Y < 0 || r.Y+r.H > 520 {
				t.Fatalf("reset button not visible in compact layout: %+v", r)
			}
			fieldLabel, ok := tt.Find(a.messages().RestBackgroundColor())
			if !ok || fieldLabel.X >= r.X || math.Abs(float64(fieldLabel.Y+fieldLabel.H/2-r.Y-r.H/2)) > 16 {
				t.Fatalf("background color label and control are not aligned: %+v %+v", fieldLabel, r)
			}
			if language == "en" {
				tt.ClickAt(r.X-30, r.Y+r.H/2)
				click(t, tt, "Hex")
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type("#22c55e")
				if a.settingsDraft.RestBackgroundColor != "#22c55e" {
					t.Fatal("color did not update in settings page")
				}
				if !tt.HasText("Hex") {
					t.Fatal("picker closed after choosing color in settings page")
				}
				tt.Key(0, ui.KeyEscape)
			}
			click(t, tt, label)
			if a.settingsDraft.RestBackgroundColor != core.DefaultRestBackgroundColor {
				t.Fatal("reset did not update color")
			}
		})
	}
}
func TestNegativeDisplayGeometry(t *testing.T) {
	b := AlertBounds(mygo.Rectangle{X: -1920, Y: -1080, Width: 1920, Height: 1080})
	if b.X != -1190 || b.Y != -1072 || b.Width != 460 {
		t.Fatal(b)
	}
	small := AlertBounds(mygo.Rectangle{Width: 320, Height: 240})
	if small.Width != 320 || small.X != 0 {
		t.Fatal(small)
	}
}

func TestAlertHasTransparentCornersAndSnooze(t *testing.T) {
	a := testApp(t)
	a.Engine.Alert = &core.Alert{Kind: "pre-rest", Message: "Break soon", Icon: "monitorOff"}
	image := ui.Render(a.alertView, 460, 96, 1)
	if runtime.GOOS != "windows" && image.RGBAAt(0, 0).A != 0 {
		t.Fatal("notification corners are opaque")
	}
	if runtime.GOOS == "windows" && image.RGBAAt(0, 0).A != 255 {
		t.Fatal("Windows notification background must fill the native window")
	}
	a.alertComposited = true
	image = ui.Render(a.alertView, 460, 96, 1)
	if image.RGBAAt(0, 0).A != 0 {
		t.Fatal("composited notification corners must be transparent")
	}
	if image.RGBAAt(10, 14).A != 0 || image.RGBAAt(10, 48).A == 0 || image.RGBAAt(44, 14).A == 0 {
		t.Fatal("notification ends must form a rounded capsule")
	}
	antialiased := false
	for y := 0; y < 30 && !antialiased; y++ {
		for x := 0; x < 40; x++ {
			alpha := image.RGBAAt(x, y).A
			if alpha > 0 && alpha < 255 {
				antialiased = true
				break
			}
		}
	}
	if !antialiased {
		t.Fatal("composited notification corner has no antialiased pixels")
	}
	_, err := a.Engine.SaveReminder(core.Reminder{Title: "Water", IconKey: "bell", IntervalMinutes: 1, RequiresConfirmation: true, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for range 60 {
		if err := a.Engine.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	if a.Engine.Alert == nil || a.Engine.Alert.OccurrenceID == "" {
		t.Fatal("missing reminder")
	}
	id := a.Engine.Alert.OccurrenceID
	tt := ui.NewTester(a.alertView, 460, 96)
	if !tt.HasText("Complete") {
		t.Fatal("completion button label is missing")
	}
	click(t, tt, "Snooze for ten working minutes")
	o, _ := a.Engine.Occurrence(id)
	if o.Status != "snoozed" || a.Engine.Alert != nil {
		t.Fatal(o)
	}
}

func TestPreRestAlertPostponesBreak(t *testing.T) {
	a := testApp(t)
	a.Engine.Alert = &core.Alert{Kind: "pre-rest", Icon: "monitorOff"}
	end := *a.Engine.State.RoundEndAt
	tt := ui.NewTester(a.alertView, 460, 96)
	click(t, tt, "Postpone 5 min")
	if *a.Engine.State.RoundEndAt != end+300 || a.Engine.Alert != nil {
		t.Fatal("postpone button did not extend the break deadline")
	}
}

func TestPauseMenuUsesCurrentLanguage(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.view, 820, 680)
	click(t, tt, "Pause for")
	if err := tt.ChooseMenuItem("1 hour"); err != nil {
		t.Fatal(err)
	}
	if a.Engine.State.PauseUntil == nil || *a.Engine.State.PauseUntil-a.Engine.Now().Unix() != 3600 {
		t.Fatal(a.Engine.State)
	}
	a.Engine.Resume()
	s := a.Engine.Settings
	s.Language = "zh-CN"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, "暂停至")
	if err := tt.ChooseMenuItem("1 小时"); err != nil {
		t.Fatal(err)
	}
	if a.Engine.State.PauseUntil == nil || *a.Engine.State.PauseUntil-a.Engine.Now().Unix() != 3600 {
		t.Fatal("language changed pause duration", a.Engine.State)
	}
}

func TestNumberInputStepsClampsAndSaves(t *testing.T) {
	a := testApp(t)
	a.page = "editor"
	a.draft = core.Reminder{Title: "Numeric interval", IconKey: "bell", IntervalMinutes: 30, Enabled: true}
	a.intervalMinutes = 30
	tt := ui.NewTester(a.view, 820, 900)
	click(t, tt, "Interval (minutes)")
	tt.Key(0, ui.KeyUp)
	if a.intervalMinutes != 31 {
		t.Fatal("number input did not step", a.intervalMinutes)
	}
	a.intervalMinutes = 240
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	if a.intervalMinutes != 240 {
		t.Fatal("number input exceeded maximum")
	}
	a.intervalMinutes = 1
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if a.intervalMinutes != 1 {
		t.Fatal("number input exceeded minimum")
	}
	a.intervalMinutes = 31
	tt.Frame()
	click(t, tt, "Save")
	for _, r := range a.Engine.ListReminders() {
		if r.Title == "Numeric interval" {
			if r.IntervalMinutes != 31 {
				t.Fatal(r)
			}
			return
		}
	}
	t.Fatal("number input was not persisted")
}

func TestStatisticsSegmentedKeyboardAndLocale(t *testing.T) {
	a := testApp(t)
	a.page = "activity"
	tt := ui.NewTester(a.view, 680, 520)
	click(t, tt, "Today")
	tt.Key(0, ui.KeyRight)
	if a.days != 7 {
		t.Fatal("segmented keyboard did not choose seven days")
	}
	s := a.Engine.Settings
	s.Language = "zh-CN"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	tt.SetLocale("zh-CN")
	tt.Frame()
	if !tt.HasText("统计") || !tt.HasText("近七天") || a.days != 7 {
		t.Fatal("locale changed statistics range", tt.Texts())
	}
	tt.Key(0, ui.KeyLeft)
	if a.days != 1 {
		t.Fatal("segmented keyboard did not choose today")
	}
}

func TestLanguageSwitchUpdatesStatusErrorsAndTitles(t *testing.T) {
	a := testApp(t)
	a.page = "settings"
	a.saveStatus = "saved"
	a.errMsg = locales.Error("errorReminderNotFound")
	tt := ui.NewTester(a.view, 820, 680)
	if !tt.HasText("Saved") || !tt.HasText("Reminder not found") || a.title() != "QingXi" {
		t.Fatal(tt.Texts())
	}
	original := a.Engine.ListReminders()[0].Title
	s := a.Engine.Settings
	s.Language = "zh-CN"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	a.settingsDraft = s
	tt.Frame()
	if !tt.HasText("已保存") || !tt.HasText("找不到提醒") || a.title() != "轻息" {
		t.Fatal(tt.Texts())
	}
	if a.Engine.ListReminders()[0].Title != original {
		t.Fatal("language switch rewrote reminder content")
	}
	a.Engine.Settings.Language = "system"
	a.Engine.SystemLanguage = "en-US"
	tt.Frame()
	if !tt.HasText("Home") || a.title() != "QingXi" {
		t.Fatal("system language not followed", tt.Texts())
	}
}

func TestHomeOmitsRoutineSaveStatus(t *testing.T) {
	a := testApp(t)
	for _, status := range []string{"saving", "saved"} {
		a.saveStatus = status
		tt := ui.NewTester(a.homeView, 680, 520)
		if tt.HasText(a.saveStatusText()) {
			t.Fatalf("home shows routine status %q", status)
		}
	}
	for _, status := range []string{"failed"} {
		a.saveStatus = status
		tt := ui.NewTester(a.homeView, 680, 520)
		if !tt.HasText(a.saveStatusText()) {
			t.Fatalf("home hides important status %q", status)
		}
	}
}

func TestRestBackgroundPresetSwatches(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.settingsView, 560, 960)
	click(t, tt, a.messages().RestColorForest())
	if a.settingsDraft.RestBackgroundColor != "#0f1a16" || !a.settingsDirty {
		t.Fatalf("forest swatch did not apply: %+v", a.settingsDraft)
	}
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}
	reopened, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
	if err != nil || reopened.Settings.RestBackgroundColor != "#0f1a16" {
		t.Fatalf("preset color did not persist: %+v %v", reopened, err)
	}
	click(t, tt, a.messages().RestColorMist())
	if a.settingsDraft.RestBackgroundColor != "#e7f0ec" {
		t.Fatalf("mist swatch did not apply: %q", a.settingsDraft.RestBackgroundColor)
	}
}

func TestDailyRestChartRendersSevenDays(t *testing.T) {
	a := testApp(t)
	seedStatisticsPreview(t, a)
	a.page = "activity"
	a.days = 7
	for _, dark := range []bool{false, true} {
		tt := ui.NewTester(a.view, 860, 680)
		tt.SetDark(dark)
		if !tt.HasText(a.messages().DailyRestTime()) {
			t.Fatalf("dark=%v: missing daily rest chart title: %v", dark, tt.Texts())
		}
		todayLabel := a.Engine.Now().Format("01-02")
		if !tt.HasText(todayLabel) {
			t.Fatalf("dark=%v: missing today bar label %q: %v", dark, todayLabel, tt.Texts())
		}
	}
}

func TestBrandThemeRespectsLightDarkAndHighContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var captured *ui.Theme
		tt := ui.NewTester(func(c *ui.Context) {
			captured = appTheme(c)
			c.SetTheme(captured)
			ui.Text(c, "theme")
		}, 320, 120)
		tt.SetDark(dark)
		tt.Frame()
		if captured == nil || captured.Dark != dark {
			t.Fatalf("dark=%v: unexpected theme %+v", dark, captured)
		}
		wantAccent := ui.Hex("#268466")
		if dark {
			wantAccent = ui.Hex("#3fb98c")
		}
		if captured.Accent != wantAccent {
			t.Fatalf("dark=%v: accent=%+v want=%+v", dark, captured.Accent, wantAccent)
		}
	}
}

func TestSidebarLeavesMaterialTransparentUnderVibrancy(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := testApp(t)
		tt := ui.NewTester(a.view, 860, 680)
		tt.SetDark(dark)
		tt.SetVibrancy(true)
		img := tt.Image()
		// Empty area of the sidebar must stay transparent so OS Vibrancy / Mica shows through.
		sidebarPx := img.RGBAAt(24, 420)
		if sidebarPx.A != 0 {
			t.Fatalf("dark=%v: sidebar pixel is opaque (%+v), blocking Vibrancy/Mica", dark, sidebarPx)
		}
		// Outer corner of the selected rounded sidebar item must stay transparent (no dark corner boxes).
		item, ok := tt.AccessByRole(ui.RoleTreeItem, "Home")
		if !ok {
			t.Fatal("home navigation tree item not found")
		}
		cornerPx := img.RGBAAt(int(item.Bounds.X), int(item.Bounds.Y))
		if cornerPx.A != 0 {
			t.Fatalf("dark=%v: selected item corner is opaque (%+v)", dark, cornerPx)
		}
		// Main content area must stay fully opaque for legibility.
		contentPx := img.RGBAAt(500, 640)
		if contentPx.A != 255 {
			t.Fatalf("dark=%v: content pixel is not opaque (%+v)", dark, contentPx)
		}
	}
}

// Optional artifact export, kept out of normal test runs. The same views
// render through the real desktop backend during native smoke testing.
func TestRenderArtifacts(t *testing.T) {
	dir := os.Getenv("QINGXI_RENDER_DIR")
	if dir == "" {
		t.Skip("set QINGXI_RENDER_DIR to export UI images")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("QINGXI_UI_AUDIT") == "1" {
		renderUIAudit(t, dir)
		return
	}
	a := testApp(t)
	for _, page := range []string{"home", "reminders", "activity", "settings", "editor"} {
		a.page = page
		a.draft = core.Reminder{Title: "Walk away", Content: "Stand up and stretch.", IntervalMinutes: 30, IconKey: "personStanding", Enabled: true}
		a.intervalMinutes = 30
		if page == "activity" {
			seedStatisticsPreview(t, a)
			a.days = 7
		}
		if page == "settings" {
			a.settingsDraft.ActiveSchedule.Enabled = true
		}
		img := ui.Render(a.view, 860, 900, 1)
		f, err := os.Create(filepath.Join(dir, page+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	settings := a.Engine.Settings
	settings.Language = "zh-CN"
	if err := a.Engine.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	a.settingsDraft = settings
	views := map[string]func(*ui.Context){"home-zh": a.view, "rest": a.restView, "alert": a.alertView}
	a.page = "home"
	a.Engine.Alert = &core.Alert{Kind: "reminder", OccurrenceID: "preview", Message: "起来活动一下，喝点水吧。", Icon: "water", RequiresConfirmation: true}
	for _, name := range []string{"home-zh", "rest", "alert"} {
		view := views[name]
		if name == "rest" {
			if err := a.Engine.StartRest("manual"); err != nil {
				t.Fatal(err)
			}
		}
		if name == "alert" {
			a.Engine.Alert = &core.Alert{Kind: "reminder", OccurrenceID: "preview", Message: "起来活动一下，喝点水吧。", Icon: "water", RequiresConfirmation: true}
		}
		w, h := 820, 680
		if name == "alert" {
			w, h = 460, 96
		}
		img := ui.Render(view, w, h, 1)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func renderUIAudit(t *testing.T, dir string) {
	t.Helper()
	for _, language := range []string{"en", "zh-CN"} {
		for _, size := range []struct {
			name          string
			width, height int
		}{{"default", 820, 680}, {"compact", 680, 520}} {
			for _, page := range []string{"home", "settings", "reminders", "editor", "activity"} {
				a := testApp(t)
				s := a.Engine.Settings
				s.Language = language
				if err := a.Engine.UpdateSettings(s); err != nil {
					t.Fatal(err)
				}
				a.settingsDraft = s
				a.page = page
				title := "Take a moment to stand and stretch today!"
				if language == "zh-CN" {
					title = "长标题检查：站起来活动肩颈，看看远处，让双眼放松，再喝一点水，保持健康工作习惯。"
				}
				title = string([]rune(title)[:min(40, len([]rune(title)))])
				if _, err := a.Engine.SaveReminder(core.Reminder{Title: title, Content: "Stand up and stretch.", IconKey: "personStanding", IntervalMinutes: 30, RequiresConfirmation: true, Enabled: true}); err != nil {
					t.Fatal(err)
				}
				a.draft = core.Reminder{Title: "", IconKey: "bell", IntervalMinutes: 30, Enabled: true}
				a.intervalMinutes = 30
				if page == "activity" {
					seedStatisticsPreview(t, a)
					a.days = 1
				}
				tt := ui.NewTester(a.view, size.width, size.height)
				tt.SetLocale(language)
				f, err := os.Create(filepath.Join(dir, page+"-"+language+"-"+size.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
				tt.SetDark(true)
				f, err = os.Create(filepath.Join(dir, page+"-"+language+"-"+size.name+"-dark.png"))
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}

func seedStatisticsPreview(t *testing.T, a *App) {
	t.Helper()
	now := a.Engine.Now()
	a.Engine.Now = func() time.Time { return now }
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	for range 13 {
		now = now.Add(time.Second)
		if err := a.Engine.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Engine.EndRest(true); err != nil {
		t.Fatal(err)
	}
	r, err := a.Engine.SaveReminder(core.Reminder{Title: a.messages().PresetBlinkTitle(), Content: a.messages().PresetBlinkContent(), IconKey: "bell", IntervalMinutes: 1, RequiresConfirmation: true, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"completed", "dismissed", "expired"} {
		for a.Engine.Alert == nil || a.Engine.Alert.OccurrenceID == "" {
			now = now.Add(time.Second)
			if err := a.Engine.Tick(); err != nil {
				t.Fatal(err)
			}
		}
		id := a.Engine.Alert.OccurrenceID
		occurrence, ok := a.Engine.Occurrence(id)
		if !ok || occurrence.ReminderID != r.ID {
			t.Fatal("unexpected preview reminder")
		}
		if err := a.Engine.FinishAlert(id, status); err != nil {
			t.Fatal(err)
		}
	}
}
