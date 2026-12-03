package desktop

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

func TestTrayCountdownVisibilityAndSettingPreservation(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		for _, enabled := range []bool{false, true} {
			a := testApp(t)
			s := a.Engine.Settings
			s.Language = language
			s.ShowTrayCountdown = enabled
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			a.settingsDraft = s
			tt := ui.NewTester(a.settingsView, 600, 1000)
			tt.SetLocale(language)
			visible := tt.HasText(a.messages().MenuBarCountdown())
			if visible != (runtime.GOOS != "windows") {
				t.Fatalf("settings visibility on %s: %v", runtime.GOOS, visible)
			}
			click(t, tt, a.messages().Sound())
			if err := a.flushSettings(); err != nil {
				t.Fatal(err)
			}
			reopened, err := core.Open(a.Engine.Store.Dir, a.Engine.Now, "en")
			if err != nil {
				t.Fatal(err)
			}
			if reopened.Settings.ShowTrayCountdown != enabled {
				t.Fatal("countdown preference was changed")
			}
		}
	}
}

func TestTrayMenuOrderAndPauseDuration(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		t.Run(language, func(t *testing.T) {
			a := testApp(t)
			s := a.Engine.Settings
			s.Language = language
			if err := a.Engine.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			a.settingsDraft = s
			menu := a.buildTrayMenu()
			items := menu.Items()
			m := a.messages()
			want := []string{a.status(), "", m.RestNow(), m.PauseTimer(), m.PauseForLabel(), m.RestartTimer(), "", m.StrictBreaks(), m.Sound()}
			if runtime.GOOS != "windows" {
				want = append(want, m.MenuBarCountdown())
			}
			want = append(want, m.LaunchAtLogin(), "", m.OpenQingXi(), m.MenuSettings(), m.CheckForUpdates(), "", m.QuitQingXi())
			if len(items) != len(want) {
				t.Fatalf("item count: %d", len(items))
			}
			for i, label := range want {
				if items[i].Label != label || (label == "" && items[i].Type != mygo.MenuItemSeparator) {
					t.Fatalf("item %d: %+v", i, items[i])
				}
			}
			if !items[0].Disabled || len(items[4].Submenu) != 5 {
				t.Fatal("status or pause submenu is invalid")
			}
			items[3].Click(items[3], nil)
			remaining := a.Engine.State.RemainingSeconds
			menu = a.buildTrayMenu()
			items = menu.Items()
			if items[3].Label != m.ResumeTimer() {
				t.Fatal("paused menu does not offer resume")
			}
			items[4].Submenu[1].Click(items[4].Submenu[1], nil)
			if a.Engine.State.PauseUntil == nil || *a.Engine.State.PauseUntil != a.Engine.Now().Unix()+3600 || a.Engine.State.RemainingSeconds != remaining {
				t.Fatal(a.Engine.State)
			}
			items[4].Submenu[4].Click(items[4].Submenu[4], nil)
			if a.Engine.State.PauseUntil != nil || a.Engine.State.RemainingSeconds != remaining {
				t.Fatal(a.Engine.State)
			}
		})
	}
}

func TestTrayMenuForcedBreakDisablesRestAndReset(t *testing.T) {
	a := testApp(t)
	s := a.Engine.Settings
	s.RestPolicy = "forced"
	if err := a.Engine.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	a.settingsDraft = s
	if err := a.Engine.StartRest("manual"); err != nil {
		t.Fatal(err)
	}
	items := a.buildTrayMenu().Items()
	if !items[2].Disabled || !items[5].Disabled {
		t.Fatal("strict break permits rest or reset")
	}
}
