package desktop

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
	"qingxi-mygo/locales"
)

func (a *App) view(c *ui.Context) {
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Scroll(c.Key(a.page)).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).FillWidth().Padding(24).Gap(18).Children(func() {
					if a.errorText() != "" && a.page != "editor" {
						ui.Text(c, a.errorText()).TextColor(c.Theme().Danger)
						ui.Button(c, a.messages().DismissError()).OnClick(func() { a.errMsg = nil })
					}
					switch a.page {
					case "settings":
						a.settingsView(c)
					case "updates":
						a.updatesView(c)
					case "reminders":
						a.remindersView(c)
					case "editor":
						a.editorView(c)
					case "activity":
						a.activityView(c)
					default:
						a.homeView(c)
					}
				})
			})
			if a.page == "editor" {
				a.editorActions(c)
			}
		})
	})
	if a.askDelete {
		switch ui.AlertDialog(c, &a.askDelete, a.messages().DeleteReminder(), a.messages().DeleteReminderMessage(), a.messages().Cancel(), a.messages().Delete()) {
		case 1:
			a.act(func() error {
				if err := a.Engine.DeleteReminder(a.draft.ID); err != nil {
					return err
				}
				a.page = "reminders"
				return nil
			})
		}
	}
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(168).Shrink(0).FillHeight().Background(t.Surface).Children(func() {
		ui.Column(c).FillWidth().Padding(24, 18).Gap(4).Children(func() {
			ui.Text(c, a.messages().AppName()).FontSize(18).Bold()
			ui.Text(c, a.messages().AppTagline()).FontSize(10).MaxLines(1).TextColor(t.TextMuted)
		})
		selected := a.page
		if selected == "editor" {
			selected = "reminders"
		} else if selected == "updates" {
			selected = "settings"
		}
		ui.Sidebar(c.Key("navigation"), &selected, func() {
			for _, tab := range []struct{ id, label, icon string }{
				{"home", a.messages().Home(), "navHome"}, {"activity", a.messages().Statistics(), "navActivity"},
				{"reminders", a.messages().Reminders(), "bell"}, {"settings", a.messages().Settings(), "navSettings"},
			} {
				v := tab
				if v.id == selected {
					selectionTheme := *t
					selectionTheme.AccentText = t.Accent
					c.SetTheme(&selectionTheme)
					ui.SidebarItem(c, v.id, icons[v.icon], v.label).Background(t.SurfacePressed).TextColor(t.Text).OnClick(func() { a.page = v.id })
					c.SetTheme(t)
				} else {
					ui.SidebarItem(c, v.id, icons[v.icon], v.label).OnClick(func() { a.page = v.id })
				}
			}
		}).FillWidth().Grow(1).Label(a.messages().NavigationPrimary()).OnChange(func() { a.page = selected })
	})
}
func (a *App) heading(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(26).Bold().Role(ui.RoleHeading).Level(1)
}
func (a *App) subheading(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(17).Bold().Role(ui.RoleHeading).Level(2)
}
func (a *App) homeView(c *ui.Context) {
	e := a.Engine
	waiting := e.State.Status == core.StatusOutsideSchedule
	a.heading(c, a.messages().Home())
	ui.Column(c).FillWidth().Padding(24).Gap(16).Center().Children(func() {
		ui.Text(c, a.status()).TextColor(c.Theme().TextMuted)
		if !waiting {
			ui.Text(c, core.FormatCountdown(e.State.RemainingSeconds)).FontSize(64).Bold()
			total := float64(e.Settings.WorkMinutes * 60)
			if e.HasRest() {
				total = float64(e.Settings.RestSeconds)
			}
			ui.Progress(c, float64(e.State.RemainingSeconds)/total).Width(400).MaxWidthPercent(100)
			ui.Text(c, a.messages().HomePlan(core.FormatDuration(e.Settings.WorkMinutes*60, e.Locale()), core.FormatDuration(e.Settings.RestSeconds, e.Locale()))).TextColor(c.Theme().TextMuted)
		}
		if e.State.PauseUntil != nil {
			ui.Text(c, a.messages().ResumeAt(time.Unix(*e.State.PauseUntil, 0).Local().Format("01-02 15:04")))
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			ui.PrimaryButton(c, a.messages().RestNow()).Disabled(e.HasRest()).OnClick(func() { a.act(a.startRest) })
			if e.State.Status == "paused" {
				ui.Button(c, a.messages().ResumeTimer()).OnClick(func() { e.Resume(); a.requestSync() })
			} else if !waiting {
				ui.Button(c, a.messages().PauseBreaks()).Tooltip(a.messages().PauseBreaksHelp()).Disabled(e.State.Status == "stopped").OnClick(func() {
					e.Pause(0, false)
					a.requestSync()
				})
				ui.MenuButton(c.Key("pause-menu"), a.messages().PauseFor(), func(menu *ui.Menu) {
					options := []struct {
						label    string
						seconds  int64
						tomorrow bool
					}{
						{a.messages().PauseThirtyMinutes(), 1800, false}, {a.messages().PauseOneHour(), 3600, false},
						{a.messages().PauseTwoHours(), 7200, false}, {a.messages().UntilTomorrow(), 0, true}, {a.messages().Indefinitely(), 0, false},
					}
					for _, option := range options {
						if menu.Item(option.label).Chosen() {
							e.Pause(option.seconds, option.tomorrow)
							a.requestSync()
						}
					}
				})
			}
			if !waiting {
				ui.Button(c, a.messages().RestartTimer()).OnClick(func() { a.act(e.StartWork) })
			}
		})
	})
	if a.saveStatus == "failed" {
		ui.Text(c, a.saveStatusText()).TextColor(c.Theme().TextMuted)
	}
}
func (a *App) settingsView(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		a.heading(c, a.messages().Settings()).Grow(1).MinWidth(0)
		if a.saveStatus != "" {
			ui.Text(c, a.saveStatusText()).TextColor(c.Theme().TextMuted).MaxLines(1)
		}
	})
	s := a.settingsDraft
	a.settingsSection(c, "break-schedule-settings", a.messages().BreakSchedule(), func() {
		work := float64(s.WorkMinutes)
		a.field(c, a.messages().WorkInterval(), func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Slider(c.Key("work-minutes"), &work, 5, 180).Step(1).Grow(1).MinWidth(0).Label(a.messages().WorkInterval()).OnChange(func() { s.WorkMinutes = int(work); a.changeSettings(s) })
				ui.Text(c, core.FormatDuration(int(work)*60, a.Engine.Locale())).Width(84).Shrink(0)
			})
		})
		durations := core.RestDurations()
		index := 0.
		for i, v := range durations {
			if v == s.RestSeconds {
				index = float64(i)
			}
		}
		a.field(c, a.messages().BreakDuration(), func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Slider(c.Key("rest-duration"), &index, 0, float64(len(durations)-1)).Step(1).Grow(1).MinWidth(0).Label(a.messages().BreakDuration()).OnChange(func() { s.RestSeconds = durations[int(index)]; a.changeSettings(s) })
				ui.Text(c, core.FormatDuration(durations[int(index)], a.Engine.Locale())).Width(84).Shrink(0)
			})
		})
		a.scheduleSettings(c)
	})
	a.settingsSection(c, "break-behavior-settings", a.messages().BreakBehavior(), func() {
		forced := s.RestPolicy == "forced"
		ui.Field(c.Key("strict"), a.messages().StrictBreaks(), func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Switch(c.Key("strict-switch"), &forced).Description(a.messages().StrictBreakHelp()).OnChange(func() {
					if forced {
						s.RestPolicy = "forced"
					} else {
						s.RestPolicy = "skippable"
					}
					a.changeSettings(s)
				})
				ui.Text(c, a.messages().StrictBreakHelp()).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0)
			})
		}).FillWidth()
		sound := s.SoundEnabled
		a.toggle(c, "sound", a.messages().Sound(), &sound, func() { s.SoundEnabled = sound; a.changeSettings(s) })
		ui.Field(c.Key("rest-background-field"), a.messages().RestBackgroundColor(), func() {
			color := ui.Hex(s.RestBackgroundColor)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.ColorWell(c.Key("rest-background-color"), &color).Label(a.messages().RestBackgroundColor()).OnChange(func() {
					s.RestBackgroundColor = fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
					a.changeSettings(s)
				})
				ui.Button(c, a.messages().ResetRestBackgroundColor()).OnClick(func() {
					s.RestBackgroundColor = core.DefaultRestBackgroundColor
					a.changeSettings(s)
				})
			})
		}).FillWidth()
		a.field(c, a.messages().RestMessages(), func() {
			ui.TextArea(c.Key("rest-messages"), &s.RestMessages).FillWidth().Height(96).
				Label(a.messages().RestMessages()).Placeholder(a.messages().RestMessagesPlaceholder()).
				OnChange(func() { a.changeSettings(s) })
		})
	})
	a.settingsSection(c, "general-settings", a.messages().General(), func() {
		tags := append([]string{"system"}, locales.Catalog.Languages()...)
		labels := []string{a.messages().LanguageSystem()}
		for _, tag := range tags[1:] {
			labels = append(labels, locales.In(tag).LanguageName())
		}
		selected := labels[0]
		for i, tag := range tags {
			if s.Language == tag {
				selected = labels[i]
			}
		}
		a.field(c, a.messages().Language(), func() {
			ui.Select(c.Key("language"), &selected, labels).Width(180).Label(a.messages().Language()).OnChange(func() {
				for i, label := range labels {
					if label == selected {
						s.Language = tags[i]
						a.changeSettings(s)
						break
					}
				}
			})
		})
		autostart := s.AutoStart
		a.toggle(c, "autostart", a.messages().LaunchAtLogin(), &autostart, func() { s.AutoStart = autostart; a.changeSettings(s) })
		if runtime.GOOS != "windows" {
			countdown := s.ShowTrayCountdown
			a.toggle(c, "tray-countdown", a.messages().MenuBarCountdown(), &countdown, func() { s.ShowTrayCountdown = countdown; a.changeSettings(s) })
		}
	})
	a.settingsSection(c, "about-settings", a.messages().AboutAndUpdates(), func() {
		a.field(c, a.messages().CurrentVersion(), func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, mygo.App.Version()).FontFeatures("tnum").MinWidth(0)
				ui.Button(c, a.messages().CheckForUpdates()).Shrink(0).OnClick(func() { a.checkForUpdates(true) })
			})
		})
		autoCheck := s.AutoCheckUpdates
		a.toggle(c, "auto-check-updates", a.messages().AutoCheckUpdates(), &autoCheck, func() {
			next := a.settingsDraft
			next.AutoCheckUpdates = autoCheck
			a.changeSettings(next)
		})
	})
}

// settingsSection draws a titled card whose fields share one aligned label column.
func (a *App) settingsSection(c *ui.Context, key, title string, fn func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().Gap(10).Children(func() {
		a.subheading(c, title)
		ui.Column(c).FillWidth().Padding(16).Radius(t.Radius).Background(t.Surface.Alpha(.45)).Border(1, t.Border.Alpha(.65)).Role(ui.RoleGroup).Label(title).Children(func() {
			ui.Form(c, fn).FillWidth()
		})
	})
}

func (a *App) field(c *ui.Context, label string, fn func()) { ui.Field(c, label, fn).FillWidth() }
func (a *App) toggle(c *ui.Context, key, label string, value *bool, change func()) {
	ui.Field(c.Key(key), label, func() { ui.Switch(c.Key(key+"-switch"), value).OnChange(change) }).FillWidth()
}
func (a *App) remindersView(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		a.heading(c, a.messages().Reminders()).Grow(1)
		ui.PrimaryButton(c, a.messages().AddReminder()).Shrink(0).Disabled(len(a.Engine.ListReminders()) >= 20).OnClick(func() {
			a.draft = core.Reminder{IconKey: "bell", IntervalMinutes: 30, Enabled: true}
			a.intervalMinutes = 30
			a.page = "editor"
			a.errMsg = nil
		})
	})
	ui.Text(c, a.messages().ReminderIntervalHelp()).TextColor(c.Theme().TextMuted)
	for _, reminder := range a.Engine.ListReminders() {
		r := reminder
		ui.Row(c.Key(r.ID)).FillWidth().Gap(12).Padding(12).Border(1, c.Theme().Border).Radius(c.Theme().Radius).AlignItems(ui.Center).Children(func() {
			drawIcon(c, r.DisplayIcon())
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, r.Title).Bold().MaxLines(2).Tooltip(r.Title)
				ui.Text(c, a.messages().ReminderSummary(core.FormatDuration(r.IntervalMinutes*60, a.Engine.Locale()), a.confirmationLabel(r.RequiresConfirmation))).MaxLines(1).Tooltip(a.confirmationLabel(r.RequiresConfirmation)).TextColor(c.Theme().TextMuted)
			})
			enabled := r.Enabled
			ui.Switch(c.Key(r.ID+"-enabled"), &enabled).Shrink(0).Label(a.messages().ReminderEnabledLabel(r.Title)).OnChange(func() { r.Enabled = enabled; a.act(func() error { _, err := a.Engine.SaveReminder(r); return err }) })
			ui.Button(c.Key(r.ID+"-edit"), a.messages().Edit()).Shrink(0).Label(a.messages().ReminderEditLabel(r.Title)).OnClick(func() { a.draft = r; a.intervalMinutes = float64(r.IntervalMinutes); a.page = "editor"; a.errMsg = nil })
		})
	}
	if len(a.Engine.ListReminders()) == 0 {
		ui.Text(c, a.messages().RemindersEmpty())
	}
}
func (a *App) confirmationLabel(required bool) string {
	if required {
		return a.messages().ConfirmationRequired()
	}
	return a.messages().PassiveReminder()
}
func (a *App) editorView(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		iconButton(c, "back", "back", a.messages().BackToReminders(), false).Size(30, 30).OnClick(func() { a.page = "reminders" })
		if a.draft.ID != "" {
			a.heading(c, a.messages().EditReminder())
		} else {
			a.heading(c, a.messages().AddReminder())
		}
	})
	selected := a.draft.DisplayIcon()
	a.field(c, a.messages().Icon(), func() {
		ui.Grid(c).Columns(7).Width(288).Gap(6).Children(func() {
			for _, key := range core.IconKeys {
				k := key
				name := a.iconName(k)
				iconButton(c, "icon-"+k, k, name, selected == k).Selected(selected == k).OnClick(func() {
					a.draft.IconKey = k
					a.draft.IconCustomized = true
				})
			}
		})
	})
	a.field(c, a.messages().Title(), func() {
		ui.TextInput(c.Key("reminder-title"), &a.draft.Title).FillWidth().Label(a.messages().Title()).Placeholder(a.messages().EditorTitlePlaceholder())
		ui.Textf(c, "%d/40", utf8.RuneCountInString(a.draft.Title)).TextColor(c.Theme().TextMuted)
	})
	a.field(c, a.messages().Content(), func() {
		ui.TextArea(c.Key("reminder-content"), &a.draft.Content).FillWidth().Height(64).Label(a.messages().Content()).Placeholder(a.messages().EditorContentPlaceholder())
		ui.Textf(c, "%d/160", utf8.RuneCountInString(a.draft.Content)).TextColor(c.Theme().TextMuted)
	})
	a.field(c, a.messages().IntervalMinutes(), func() {
		ui.NumberInput(c.Key("reminder-interval"), &a.intervalMinutes, 1, 240, 1).Label(a.messages().IntervalMinutes()).Description(a.messages().EditorIntervalHelp())
	})
	ui.Form(c, func() {
		a.toggle(c, "confirmation", a.messages().ConfirmationRequired(), &a.draft.RequiresConfirmation, func() {})
		a.toggle(c, "reminder-enabled", a.messages().Enabled(), &a.draft.Enabled, func() {})
	}).FillWidth()
	minutes := a.intervalMinutes
	if a.draft.RequiresConfirmation && minutes > 0 && minutes < 5 {
		ui.Text(c, a.messages().ReminderHighFrequencyHelp()).TextColor(c.Theme().Warning)
	}
}
func (a *App) editorCandidate() (core.Reminder, string) {
	candidate := a.draft
	minutes := a.intervalMinutes
	validNumber := !math.IsNaN(minutes) && !math.IsInf(minutes, 0) && minutes >= 1 && minutes <= 240 && math.Trunc(minutes) == minutes
	if validNumber {
		candidate.IntervalMinutes = int(minutes)
	} else {
		candidate.IntervalMinutes = 0
	}
	if err := candidate.Validate(); err != nil || !validNumber {
		switch {
		case strings.TrimSpace(candidate.Title) == "":
			return candidate, a.messages().EditorTitleRequired()
		case utf8.RuneCountInString(strings.TrimSpace(candidate.Title)) > 40:
			return candidate, a.messages().EditorTitleTooLong()
		case utf8.RuneCountInString(candidate.Content) > 160:
			return candidate, a.messages().EditorContentTooLong()
		case !validNumber:
			return candidate, a.messages().EditorIntervalInvalid()
		default:
			return candidate, locales.ErrorText(a.Engine.Locale(), err)
		}
	}
	return candidate, ""
}
func (a *App) editorActions(c *ui.Context) {
	candidate, hint := a.editorCandidate()
	ui.Column(c).FillWidth().Padding(12, 24).Gap(8).Background(c.Theme().Background).BorderWidth(1, 0, 0, 0).BorderColor(c.Theme().Border).Shrink(0).Children(func() {
		if a.errorText() != "" {
			ui.Text(c, a.errorText()).TextColor(c.Theme().Danger)
		} else if hint != "" {
			ui.Text(c, hint).TextColor(c.Theme().TextMuted)
		}
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.PrimaryButton(c, a.messages().Save()).Disabled(hint != "").OnClick(func() {
				a.act(func() error {
					if _, err := a.Engine.SaveReminder(candidate); err != nil {
						return err
					}
					a.page = "reminders"
					return nil
				})
			})
			if a.draft.ID != "" {
				ui.Spacer(c)
				ui.Button(c, a.messages().DeleteReminder()).TextColor(c.Theme().Danger).OnClick(func() { a.askDelete = true })
			}
		})
	})
}
func (a *App) activityView(c *ui.Context) {
	a.heading(c, a.messages().Statistics())
	rangeIndex := 0
	if a.days == 7 {
		rangeIndex = 1
	}
	ui.Segmented(c.Key("statistics-range"), &rangeIndex, a.messages().Today(), a.messages().Last7Days()).AlignSelf(ui.Start).Label(a.messages().StatisticsRange()).OnChange(func() {
		if rangeIndex == 1 {
			a.days = 7
		} else {
			a.days = 1
		}
	})
	summary := a.Engine.Summary(a.days)
	a.subheading(c, a.messages().BreakActivity())
	a.metrics(c, [][2]string{{strconv.Itoa(summary.CompletedCount), a.messages().Completed()}, {core.FormatDuration(int(summary.RestSeconds), a.Engine.Locale()), a.messages().RestTime()}, {strconv.Itoa(summary.SkippedCount), a.messages().Skipped()}, {strconv.Itoa(summary.InterruptedCount), a.messages().Interrupted()}})
	if summary.TotalCount == 0 {
		ui.Text(c, a.messages().RestActivityEmpty()).TextColor(c.Theme().TextMuted)
	}
	if a.days == 7 && summary.RestSeconds > 0 {
		ui.Text(c, a.messages().DailyRestTime()).Bold()
		maxSeconds := int64(1)
		for _, day := range summary.Days {
			maxSeconds = max(maxSeconds, day.RestSeconds)
		}
		for _, day := range summary.Days {
			d := day
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, d.Date[5:]).Width(52)
				ui.Progress(c, float64(d.RestSeconds)/float64(maxSeconds)).Grow(1).Label(d.Date)
				ui.Text(c, core.FormatDuration(int(d.RestSeconds), a.Engine.Locale())).Width(95)
			})
		}
	}
	a.subheading(c, a.messages().ReminderActivity())
	rate := "—"
	if summary.CompletionRate != nil {
		rate = fmt.Sprintf("%.0f%%", *summary.CompletionRate*100)
	}
	a.metrics(c, [][2]string{{strconv.Itoa(summary.ReminderCount), a.messages().RemindersLabel()}, {strconv.Itoa(summary.ConfirmationCount), a.messages().Confirmed()}, {rate, a.messages().CompletionRate()}})
	if len(summary.ByReminder) == 0 {
		ui.Text(c, a.messages().ReminderActivityEmpty()).TextColor(c.Theme().TextMuted)
	}
	for _, r := range summary.ByReminder {
		ui.Row(c.Key(r.ReminderID)).FillWidth().Gap(12).Children(func() {
			ui.Text(c, r.ReminderTitle).Grow(1).MinWidth(0).MaxLines(2).Tooltip(r.ReminderTitle)
			value := a.messages().Passive()
			if r.CompletionRate != nil {
				value = fmt.Sprintf("%d/%d", r.ConfirmationCount, r.ConfirmationRequiredCount)
			}
			ui.Textf(c, "%d · %s", r.ReminderCount, value)
		})
	}
}
func (a *App) metrics(c *ui.Context, values [][2]string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Stretch).Children(func() {
		for _, v := range values {
			ui.Column(c).Basis(104).MinWidth(104).Grow(1).Padding(12).Gap(8).Radius(t.Radius).Background(t.Surface.Alpha(.45)).Border(1, t.Border.Alpha(.65)).Role(ui.RoleGroup).Label(v[1]).Children(func() {
				ui.Text(c, v[0]).FontSize(22).Bold().FontFeatures("tnum").MinWidth(0).MaxLines(1).Tooltip(v[0])
				ui.Text(c, v[1]).TextColor(t.TextMuted).MaxLines(2)
			})
		}
	})
}
func (a *App) restView(c *ui.Context) {
	color := ui.Hex(a.Engine.Settings.RestBackgroundColor)
	theme := restTheme(color)
	c.SetTheme(theme)
	ui.Column(c).Fill().Padding(32).Center().Gap(24).Children(func() {
		ui.Text(c, a.Engine.RestMessage()).FontSize(26).MaxWidthPercent(100)
		ui.Text(c, core.FormatCountdown(a.Engine.State.RemainingSeconds)).FontSize(80).Bold()
		if a.Engine.State.Status == "paused" {
			ui.Text(c, a.messages().Paused())
			ui.Button(c, a.messages().ResumeTimer()).OnClick(func() { a.Engine.Resume(); a.requestSync() })
		}
		ui.Progress(c, float64(a.Engine.State.RemainingSeconds)/float64(max(1, a.Engine.Settings.RestSeconds))).Width(380).MaxWidthPercent(100)
		if a.Engine.Settings.RestPolicy == "forced" {
			ui.Button(c, a.messages().EmergencyExit()).OnClick(func() { a.askExit = true; a.requestSync() })
		} else {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.Button(c, a.messages().PostponeRest()).Disabled(!a.Engine.CanPostponeActiveRest()).OnClick(func() { a.act(a.Engine.PostponeActiveRest) })
				ui.Button(c, a.messages().SkipBreak()).OnClick(func() { a.act(func() error { return a.Engine.EndRest(false) }) })
			})
		}
		if a.errorText() != "" {
			ui.Text(c, a.errorText()).TextColor(theme.Text)
		}
	})
	if a.askExit {
		switch ui.AlertDialog(c, &a.askExit, a.messages().EmergencyExit(), a.messages().EmergencyExitMessage(), a.messages().KeepResting(), a.messages().EndBreak()) {
		case 1:
			a.act(func() error { return a.Engine.EndRest(true) })
		}
	}
}

func restTheme(color ui.Color) *ui.Theme {
	linear := func(value uint8) float64 {
		v := float64(value) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	luminance := 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
	theme := ui.DarkTheme()
	if luminance > 0.179 {
		theme = ui.LightTheme()
		theme.Text = ui.Hex("#000000")
	} else {
		theme.Text = ui.Hex("#ffffff")
	}
	theme.Background = color
	return theme
}
func (a *App) alertView(c *ui.Context) {
	// The window is transparent; only the inset notification is painted.
	c.Root().Background(ui.Transparent)
	alert := a.Engine.Alert
	if alert == nil {
		return
	}
	message := alert.Message
	if alert.Kind == "pre-rest" {
		message = a.messages().PreRestNotice(30, core.FormatDuration(a.Engine.Settings.RestSeconds, a.Engine.Locale()))
	}
	container := ui.Column(c).Fill().Center()
	if runtime.GOOS == "windows" && !a.alertComposited {
		c.Root().Background(c.Theme().Surface)
	} else {
		container.Padding(8)
	}
	container.Children(func() {
		row := ui.Row(c).FillWidth().MinHeight(72).Padding(14).Gap(12).Radius(36).Border(1, c.Theme().Text.Alpha(.22)).Background(c.Theme().Surface).AlignItems(ui.Center)
		if runtime.GOOS == "windows" && !a.alertComposited {
			row.Fill().Radius(0)
		} else {
			row.Shadow(0, 1, 6, 0, ui.RGBA(0, 0, 0, .22))
		}
		row.Children(func() {
			drawIcon(c, alert.Icon)
			ui.Text(c, message).Grow(1).MinWidth(0).MaxLines(2).Tooltip(message)
			if alert.Kind == "pre-rest" {
				ui.Button(c, a.messages().PostponeRest()).Radius(999).Disabled(!a.Engine.CanPostponeRest()).OnClick(func() {
					a.Engine.PostponeRest()
					a.requestSync()
				})
				iconButton(c, "close-alert", "close", a.messages().Close(), false).Radius(999).OnClick(func() { a.act(a.Engine.DismissVisibleAlert) })
			} else if alert.Kind == "reminder" && alert.RequiresConfirmation {
				ui.Button(c, a.messages().Snooze()).Radius(999).Label(a.messages().SnoozeHelp()).OnClick(func() {
					id := alert.OccurrenceID
					a.act(func() error { return a.Engine.SnoozeAlert(id) })
				})
				ui.PrimaryButton(c, a.messages().Complete()).Radius(999).OnClick(func() { id := alert.OccurrenceID; a.act(func() error { return a.Engine.FinishAlert(id, "completed") }) })
			} else {
				iconButton(c, "close-alert", "close", a.messages().Close(), false).Radius(999).OnClick(func() { a.act(a.Engine.DismissVisibleAlert) })
			}
		})
	})
}

func drawIcon(c *ui.Context, key string) {
	icon := icons[key]
	if icon == nil {
		icon = icons["bell"]
	}
	ui.Icon(c, icon).Width(24).Height(24)
}
func (a *App) iconName(key string) string {
	switch key {
	case "blink":
		return a.messages().PresetBlinkTitle()
	case "water":
		return a.messages().PresetWaterTitle()
	case "bell":
		return a.messages().IconBell()
	case "monitorOff":
		return a.messages().IconMonitorOff()
	case "personStanding":
		return a.messages().IconPersonStanding()
	case "accessibility":
		return a.messages().IconAccessibility()
	case "footprints":
		return a.messages().IconFootprints()
	case "mountain":
		return a.messages().IconMountain()
	case "wind":
		return a.messages().IconWind()
	case "heartPulse":
		return a.messages().IconHeartPulse()
	case "hand":
		return a.messages().IconHand()
	case "pill":
		return a.messages().IconPill()
	case "apple":
		return a.messages().IconApple()
	case "moon":
		return a.messages().IconMoon()
	}
	return a.messages().IconBell()
}
