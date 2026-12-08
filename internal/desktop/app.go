package desktop

import (
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"time"

	"qingxi-mygo/internal/core"
	"qingxi-mygo/internal/native"
	"qingxi-mygo/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

type App struct {
	Engine             *core.Engine
	main, alert        *mygo.Window
	rests              map[int64]*mygo.Window
	tray               *mygo.Tray
	menu               *mygo.Menu
	statusItem         *mygo.MenuItem
	menuSignature      string
	page               string
	draft              core.Reminder
	intervalMinutes    float64
	askDelete, askExit bool
	days               int
	errMsg             error
	saveStatus         string
	settingsDue        time.Time
	settingsDraft      core.Settings
	scheduleDraft      *scheduleEditor
	settingsDirty      bool
	visibleAlert       string
	alertComposited    bool
	quitting           bool
	tone               *audio.Sound
	syncQueued         bool
	updates            updateState
}

func Start(dir string, icon []byte, show bool) error {
	if !mygo.App.RequestSingleInstanceLock() {
		mygo.App.Quit()
		return nil
	}
	language := locales.Match(mygo.App.PreferredLanguages())
	e, err := core.Open(dir, time.Now, language)
	if err != nil {
		return err
	}
	a := &App{Engine: e, page: "home", days: 1, rests: map[int64]*mygo.Window{}, settingsDraft: e.Settings, tone: makeTone()}
	cleanup := native.Install()
	a.main = mygo.NewWindow(mygo.WindowOptions{
		Title:          a.title(),
		Width:          860,
		Height:         680,
		MinWidth:       680,
		MinHeight:      520,
		Hidden:         true,
		TitleBarStyle:  mygo.TitleBarHiddenInset,
		TitleBarHeight: 38,
		Vibrancy:       mygo.VibrancySidebar,
		Content:        ui.View(a.view),
	})
	a.main.OnClose(func(event *mygo.CloseEvent) {
		if !a.quitting {
			event.PreventDefault()
			a.main.Hide()
			if !a.Engine.HasRest() {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
		}
	})
	alertOptions := mygo.WindowOptions{Title: a.messages().ReminderWindowTitle(), Width: 460, Height: 96, Hidden: true, Frameless: true, Panel: true, DisableResize: true, DisableMaximize: true, DisableMinimize: true, DisableShadow: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, Content: ui.View(a.alertView)}
	if runtime.GOOS == "windows" {
		// MyGo allocates a composited surface only at window creation.
		alertOptions.Vibrancy = mygo.VibrancySidebar
	}
	a.alert = mygo.NewWindow(alertOptions)
	a.alertComposited = native.PrepareAlert(a.alert)
	a.alert.OnClose(func(event *mygo.CloseEvent) {
		if !a.quitting {
			event.PreventDefault()
			a.act(a.Engine.DismissVisibleAlert)
		}
	})
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "app.qingxi.tray", Icon: icon, IconIsTemplate: false, ToolTip: a.title()})
	if err != nil {
		cleanup()
		a.main.Destroy()
		a.alert.Destroy()
		return err
	}
	a.tray.OnClick(func() {
		if runtime.GOOS == "windows" {
			a.show("home")
		} else {
			a.popup()
		}
	})
	a.tray.OnRightClick(a.popup)
	if runtime.GOOS == "windows" {
		mygo.App.SetMenu(nil)
	} else {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
	}
	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.show("home") })
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if e.HasRest() && !a.quitting {
			event.PreventDefault()
			return
		}
		if err := a.flushSettings(); err != nil {
			a.errMsg = err
			event.PreventDefault()
			a.quitting = false
			a.show("settings")
			return
		}
		if err := e.Shutdown(); err != nil {
			a.errMsg = err
			event.PreventDefault()
			a.quitting = false
			a.show("home")
			return
		}
		a.quitting = true
		native.EndPresentation()
	})
	stop := make(chan struct{})
	mygo.App.OnQuit(func() {
		close(stop)
		if a.updates.cancel != nil {
			a.updates.cancel()
		}
		cleanup()
	})
	inactive := func(reason string, on bool) { a.act(func() error { return e.SetInactive(reason, on) }) }
	mygo.Power.OnLockScreen(func() { inactive("locked", true) })
	mygo.Power.OnUnlockScreen(func() { inactive("locked", false) })
	mygo.Power.OnSuspend(func() { inactive("suspended", true) })
	mygo.Power.OnResume(func() { inactive("suspended", false) })
	mygo.App.OnLocaleChanged(func(language string) {
		if e.Settings.Language == "system" {
			e.SystemLanguage = language
			a.sync()
		}
	})
	mygo.Screen.OnDisplaysChanged(func() { a.syncRestWindows() })
	if native.InitiallyLocked() {
		if err = e.SetInactive("locked", true); err != nil {
			return err
		}
	}
	if err = e.StartWork(); err != nil {
		return err
	}
	a.updates = newUpdateState(time.Now())
	a.applyLocale()
	a.sync()
	if show {
		a.show("home")
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				mygo.RunOnMain(func() {
					if a.quitting {
						return
					}
					startingScheduledRest := e.State.Status == "working" && e.State.RoundEndAt != nil && *e.State.RoundEndAt <= e.Now().Unix()
					if a.settingsDirty && (!time.Now().Before(a.settingsDue) || startingScheduledRest) {
						if err := a.flushSettings(); err != nil {
							a.errMsg = err
						}
					}
					if err := e.Tick(); err != nil {
						a.errMsg = err
						log.Print(err)
					}
					a.sync()
					a.tickUpdate(now)
				})
			}
		}
	}()
	return nil
}
func (a *App) title() string              { return a.messages().AppName() }
func (a *App) messages() locales.Messages { return a.Engine.Messages() }
func (a *App) act(fn func() error) {
	if err := fn(); err != nil {
		a.errMsg = err
	} else {
		a.errMsg = nil
	}
	a.requestSync()
}
func (a *App) startRest() error {
	if err := a.flushSettings(); err != nil {
		return err
	}
	return a.Engine.StartRest("manual")
}
func (a *App) requestSync() {
	if a.main == nil || a.syncQueued {
		return
	}
	a.syncQueued = true
	go a.main.Update(func() {
		a.syncQueued = false
		if !a.quitting {
			a.sync()
		}
	})
}
func (a *App) show(page string) {
	a.page = page
	if a.main != nil {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
		a.main.Show()
		a.main.Focus()
		a.main.Invalidate()
	}
}
func (a *App) sync() {
	a.syncRestWindows()
	a.syncUpdate()
	a.syncAlert()
	a.refreshMenu()
	a.refreshStatus()
	if a.main != nil {
		a.main.SetTitle(a.title())
		if a.main.IsVisible() {
			a.main.Invalidate()
		}
	}
	if a.alert != nil {
		a.alert.SetTitle(a.messages().ReminderWindowTitle())
	}
	for _, w := range a.rests {
		w.SetTitle(a.messages().TakeABreak())
		if w.IsVisible() {
			w.Invalidate()
		}
	}
}
func (a *App) syncRestWindows() {
	if a.main == nil {
		return
	}
	if !a.Engine.HasRest() {
		hadRestWindows := len(a.rests) > 0
		for id, w := range a.rests {
			w.Destroy()
			delete(a.rests, id)
		}
		native.EndPresentation()
		a.askExit = false
		if hadRestWindows && !a.main.IsVisible() {
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
		}
		return
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		a.errMsg = locales.Error("errorNoDisplay")
		a.act(func() error { return a.Engine.EndRest(true) })
		return
	}
	present := map[int64]bool{}
	for _, display := range displays {
		d := display
		present[d.ID] = true
		w := a.rests[d.ID]
		created := w == nil
		if w == nil {
			w = mygo.NewWindow(mygo.WindowOptions{Title: a.messages().TakeABreak(), Width: d.Bounds.Width, Height: d.Bounds.Height, Hidden: true, Frameless: true, DisableShadow: true, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableClose: true, DisableFullScreen: true, AlwaysOnTop: true, BackgroundColor: a.Engine.Settings.RestBackgroundColor, Content: ui.View(a.restView)})
			a.rests[d.ID] = w
			w.OnClose(func(event *mygo.CloseEvent) {
				if !a.quitting {
					event.PreventDefault()
				}
			})
		}
		if w.Bounds() != d.Bounds {
			w.SetBounds(d.Bounds)
		}
		w.SetVisibleOnAllWorkspaces(true)
		if created {
			// Hidden native UI windows may not draw a first frame until shown.
			native.PrepareRest(w)
			w.Show()
			w.Focus()
			native.BeginPresentation()
		}
	}
	for id, w := range a.rests {
		if !present[id] {
			w.Destroy()
			delete(a.rests, id)
		}
	}
}
func (a *App) syncAlert() {
	if a.alert == nil {
		return
	}
	alert := a.Engine.Alert
	if alert == nil || a.Engine.HasRest() {
		a.alert.Hide()
		a.visibleAlert = ""
		return
	}
	key := fmt.Sprintf("%s:%s:%d", alert.Kind, alert.OccurrenceID, alert.Deadline)
	if key != a.visibleAlert {
		a.visibleAlert = key
		d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
		a.alert.SetBounds(AlertBounds(d.WorkArea))
		if !a.alertComposited {
			native.ShapeAlert(a.alert)
		}
		native.NonActivating(a.alert, !alert.RequiresConfirmation)
		a.alert.Invalidate()
		a.alert.ShowInactive()
		if a.Engine.Settings.SoundEnabled {
			a.tone.Play()
		}
	}
	a.alert.Invalidate()
}

// AlertBounds is in DIPs, including negative monitor origins. The native
// backend handles each monitor's pixel scale.
func AlertBounds(area mygo.Rectangle) mygo.Rectangle {
	width := min(460, area.Width)
	return mygo.Rectangle{X: area.X + (area.Width-width)/2, Y: area.Y + 8, Width: width, Height: 96}
}
func (a *App) applyLocale() {
	if a.main == nil {
		return
	}
	language := a.Engine.Settings.Language
	if language == "system" {
		language = ""
	}
	mygo.App.SetLocale(language)
}
func (a *App) changeSettings(s core.Settings) {
	a.settingsDraft = s
	a.settingsDirty = true
	a.settingsDue = time.Now().Add(450 * time.Millisecond)
	a.saveStatus = "saving"
	a.requestSync()
}
func (a *App) flushSettings() error {
	if !a.settingsDirty {
		return nil
	}
	s := a.settingsDraft
	if err := s.Validate(); err != nil {
		return err
	}
	old := a.Engine.Settings
	changedLogin := s.AutoStart != old.AutoStart
	if changedLogin && a.main != nil {
		if err := mygo.App.SetOpenAtLogin(s.AutoStart); err != nil {
			a.settingsDraft.AutoStart = old.AutoStart
			a.settingsDirty = false
			a.saveStatus = "failed"
			return err
		}
	}
	if err := a.Engine.UpdateSettings(s); err != nil {
		if changedLogin && a.main != nil {
			_ = mygo.App.SetOpenAtLogin(old.AutoStart)
		}
		return err
	}
	if s.RestBackgroundColor != old.RestBackgroundColor {
		for _, w := range a.rests {
			if err := w.SetBackgroundColor(s.RestBackgroundColor); err != nil {
				log.Print(err)
			}
		}
	}
	a.settingsDirty = false
	a.saveStatus = "saved"
	if s.Language != old.Language {
		a.applyLocale()
	}
	return nil
}
func (a *App) popup() {
	a.refreshMenu()
	a.refreshStatus()
	a.tray.SetMenu(a.menu)
	a.tray.PopUpMenu()
	a.tray.SetMenu(nil)
}
func (a *App) refreshStatus() {
	if a.tray == nil {
		return
	}
	state := a.Engine.State
	status := a.status()
	remaining := core.FormatCountdown(state.RemainingSeconds)
	waiting := state.Status == core.StatusOutsideSchedule
	label := status
	if !waiting {
		label = a.messages().TrayStatus(status, remaining)
		if state.PauseUntil != nil {
			label = a.messages().TrayPausedUntil(status, remaining, time.Unix(*state.PauseUntil, 0).Local().Format("01-02 15:04"))
		}
	}
	if a.statusItem != nil {
		a.statusItem.SetLabel(label)
	}
	title := ""
	if a.Engine.Settings.ShowTrayCountdown && !waiting {
		title = remaining
		if state.Status == "resting" {
			title = a.messages().TrayRestCountdown(title)
		}
		if state.Status == "paused" {
			title = a.messages().TrayPausedCountdown(title)
		}
	}
	a.tray.SetTitle(title)
	a.tray.SetToolTip(a.messages().TrayTooltip(a.title(), label))
}
func (a *App) status() string {
	switch a.Engine.State.Status {
	case "working":
		return a.messages().NextBreak()
	case "resting":
		return a.messages().Resting()
	case "paused":
		return a.messages().Paused()
	case core.StatusOutsideSchedule:
		return a.messages().OutsideSchedule()
	default:
		return a.messages().Stopped()
	}
}
func (a *App) refreshMenu() {
	if a.tray == nil {
		return
	}
	e := a.Engine
	signature := fmt.Sprintf("%s:%v:%s", e.State.Status, e.Settings, e.Locale())
	if signature == a.menuSignature {
		return
	}
	a.menuSignature = signature
	a.menu = a.buildTrayMenu()
	// Attach only for the duration of popup(), retaining Windows left-click
	// = open and avoiding the backend opening a second menu on right-click.
}

func (a *App) buildTrayMenu() *mygo.Menu {
	e := a.Engine
	item := func(label string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(_ *mygo.MenuItem, _ *mygo.Window) { fn(); a.requestSync() }}
	}
	action := func(label string, fn func() error) *mygo.MenuItem { return item(label, func() { a.act(fn) }) }
	check := func(label string, on bool, change func(*core.Settings)) *mygo.MenuItem {
		it := item(label, func() { s := a.settingsDraft; change(&s); a.changeSettings(s); a.act(a.flushSettings) })
		it.Type = mygo.MenuItemCheckbox
		it.Checked = on
		return it
	}
	a.statusItem = &mygo.MenuItem{Label: a.status(), Disabled: true}
	pauseLabel := a.messages().PauseTimer()
	pause := func() { e.Pause(0, false) }
	if e.State.Status == "paused" {
		pauseLabel = a.messages().ResumeTimer()
		pause = e.Resume
	}
	pauseOptions := []*mygo.MenuItem{}
	for _, v := range []int64{1800, 3600, 7200} {
		seconds := v
		pauseOptions = append(pauseOptions, item(core.FormatDuration(int(v), e.Locale()), func() { e.PauseFor(seconds, false) }))
	}
	pauseOptions = append(pauseOptions, item(a.messages().UntilTomorrow(), func() { e.PauseFor(0, true) }), item(a.messages().Indefinitely(), func() { e.PauseFor(0, false) }))
	waiting := e.State.Status == core.StatusOutsideSchedule
	pauseItem := item(pauseLabel, pause)
	pauseItem.Disabled = waiting
	restartItem := action(a.messages().RestartTimer(), e.StartWork)
	restartItem.Disabled = waiting
	items := []*mygo.MenuItem{
		a.statusItem,
		mygo.Separator(),
		action(a.messages().RestNow(), a.startRest),
		pauseItem,
		{Label: a.messages().PauseForLabel(), Submenu: pauseOptions, Disabled: waiting},
		restartItem,
		mygo.Separator(),
		check(a.messages().StrictBreaks(), e.Settings.RestPolicy == "forced", func(s *core.Settings) {
			if s.RestPolicy == "forced" {
				s.RestPolicy = "skippable"
			} else {
				s.RestPolicy = "forced"
			}
		}),
		check(a.messages().Sound(), e.Settings.SoundEnabled, func(s *core.Settings) { s.SoundEnabled = !s.SoundEnabled }),
	}
	if runtime.GOOS != "windows" {
		items = append(items, check(a.messages().MenuBarCountdown(), e.Settings.ShowTrayCountdown, func(s *core.Settings) { s.ShowTrayCountdown = !s.ShowTrayCountdown }))
	}
	items = append(items,
		check(a.messages().LaunchAtLogin(), e.Settings.AutoStart, func(s *core.Settings) { s.AutoStart = !s.AutoStart }),
		mygo.Separator(),
		item(a.messages().OpenQingXi(), func() { a.show("home") }),
		item(a.messages().MenuSettings(), func() { a.show("settings") }),
		item(a.messages().CheckForUpdates(), func() { a.checkForUpdates(true) }),
		mygo.Separator(),
		item(a.messages().QuitQingXi(), func() { a.quitting = true; mygo.App.Quit() }),
	)
	if e.HasRest() {
		for _, i := range items {
			if i.Label == a.messages().RestartTimer() || i.Label == a.messages().RestNow() {
				i.Disabled = e.Settings.RestPolicy == "forced"
			}
		}
	}
	return mygo.NewMenu(items)
}
func makeTone() *audio.Sound {
	const rate = 44100
	samples := make([]float32, int(.17*rate))
	for i := range samples {
		t := float64(i) / rate
		gain := .12 * math.Exp(-t*32) * min(1, t/.02)
		samples[i] = float32(gain * math.Sin(2*math.Pi*620*t))
	}
	return audio.NewSound(rate, 1, samples)
}
func (a *App) errorText() string {
	return strings.TrimSpace(locales.ErrorText(a.Engine.Locale(), a.errMsg))
}

func (a *App) saveStatusText() string {
	switch a.saveStatus {
	case "saving":
		return a.messages().Saving()
	case "saved":
		return a.messages().Saved()
	case "failed":
		return a.messages().SaveFailed()
	}
	return ""
}
