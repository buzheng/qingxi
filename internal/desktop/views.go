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
	t := a.applyAppChrome(c)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
			a.contentTopBar(c)
			ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Scroll(c.Key(a.page)).Fill().Children(func() {
					pageContainer(c, func() {
						if a.errorText() != "" && a.page != "editor" {
							a.errorBanner(c)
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
				if bar := c.TitleBar(); bar.Height > 0 && bar.Right == 0 {
					// Transparent top drag strip on macOS so the user can drag the window
					// from the upper edge of the content pane without clipping scrolled text.
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(28).DragWindow()
				}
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

func (a *App) errorBanner(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("error-banner")).FillWidth().Padding(10, 14).Gap(10).Radius(t.Radius).
		Background(t.Danger.Alpha(.10)).Border(1, t.Danger.Alpha(.32)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.errorText()).FontSize(13).TextColor(t.Danger).Grow(1).MinWidth(0).Role(ui.RoleAlert)
		ui.Button(c, a.messages().DismissError()).Radius(999).Shrink(0).OnClick(func() { a.errMsg = nil })
	})
}

func (a *App) heading(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(22).FontWeight(700).LetterSpacing(-0.3).Role(ui.RoleHeading).Level(1)
}

func (a *App) subheading(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(c.Theme().TextMuted).Role(ui.RoleHeading).Level(2)
}

func (a *App) surfaceCard(c *ui.Context, key string, fn func()) ui.Element {
	t := c.Theme()
	card := ui.Column(c.Key(key)).FillWidth().Padding(16).Gap(12).Radius(12).
		Background(cardSurface(t)).Border(1, cardBorder(t))
	if !t.Dark {
		card.Shadow(0, 1, 3, 0, ui.RGBA(18, 32, 24, .05))
	}
	return card.Children(fn)
}

func (a *App) homeView(c *ui.Context) {
	t := c.Theme()
	e := a.Engine
	waiting := e.State.Status == core.StatusOutsideSchedule
	accent := statusColor(t, e.State.Status)

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		a.heading(c, a.messages().Home()).Grow(1).MinWidth(0)
	})

	hero := ui.Column(c.Key("home-hero")).FillWidth().Padding(24, 24, 22, 24).Gap(18).Center().Radius(16).
		Background(cardSurface(t)).Border(1, cardBorder(t))
	if !t.Dark {
		hero.Shadow(0, 2, 10, 0, ui.RGBA(18, 32, 24, .06))
	}
	hero.Children(func() {
		if !waiting {
			total := float64(e.Settings.WorkMinutes * 60)
			if e.HasRest() {
				total = float64(e.Settings.RestSeconds)
			}
			progress := float64(e.State.RemainingSeconds) / max(1, total)
			countdownRing(c, progress, accent, e.State.Status != "stopped", func() {
				ui.Row(c).Padding(4, 10).Radius(999).Gap(6).AlignItems(ui.Center).
					Background(accent.Alpha(.12)).Border(1, accent.Alpha(.22)).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(accent).Shrink(0)
					ui.Text(c, a.status()).FontSize(11.5).FontWeight(600).TextColor(accent).MaxLines(1)
				})
				ui.Text(c, core.FormatCountdown(e.State.RemainingSeconds)).
					FontSize(48).FontWeight(600).FontFeatures("tnum").LetterSpacing(-1.5).MaxLines(1)
				if e.State.PauseUntil != nil {
					ui.Text(c, a.messages().ResumeAt(time.Unix(*e.State.PauseUntil, 0).Local().Format("01-02 15:04"))).
						FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).MaxLines(1)
				}
			})
			ui.Box(c).Padding(5, 12).Radius(999).Background(t.Surface).Border(1, t.Border.Alpha(.7)).Children(func() {
				ui.Text(c, a.messages().HomePlan(core.FormatDuration(e.Settings.WorkMinutes*60, e.Locale()), core.FormatDuration(e.Settings.RestSeconds, e.Locale()))).
					FontSize(12).TextColor(t.TextMuted).MaxLines(1)
			})
		} else {
			ui.Column(c).Padding(24, 16).Center().Gap(12).Children(func() {
				iconBadge(c, "moon", 52, 24, false)
				ui.Text(c, a.status()).FontSize(17).FontWeight(600).TextColor(t.Text)
				ui.Text(c, a.messages().HomePlan(core.FormatDuration(e.Settings.WorkMinutes*60, e.Locale()), core.FormatDuration(e.Settings.RestSeconds, e.Locale()))).
					FontSize(12.5).TextColor(t.TextMuted)
			})
		}

		ui.Row(c).Gap(8).Wrap().Center().Children(func() {
			ui.PrimaryButton(c, a.messages().RestNow()).Radius(999).Disabled(e.HasRest()).OnClick(func() { a.act(a.startRest) })
			if e.State.Status == "paused" {
				ui.Button(c, a.messages().ResumeTimer()).Radius(999).OnClick(func() { e.Resume(); a.requestSync() })
			} else if !waiting {
				ui.Button(c, a.messages().PauseBreaks()).Radius(999).Tooltip(a.messages().PauseBreaksHelp()).Disabled(e.State.Status == "stopped").OnClick(func() {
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
				}).Radius(999)
			}
			if !waiting {
				ui.Button(c, a.messages().RestartTimer()).Radius(999).OnClick(func() { a.act(e.StartWork) })
			}
		})
	})

	today := e.Summary(1)
	ui.Row(c.Key("home-today-strip")).FillWidth().Padding(12, 16).Gap(10).Radius(12).
		Background(cardSurface(t)).Border(1, cardBorder(t)).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent.Alpha(.75)).Shrink(0)
		ui.Text(c, a.messages().HomeTodaySummary(today.CompletedCount, core.FormatDuration(int(today.RestSeconds), e.Locale()))).
			FontSize(12.5).FontFeatures("tnum").TextColor(t.TextMuted).Grow(1).MinWidth(0).MaxLines(1)
	})

	if a.saveStatus == "failed" {
		ui.Text(c, a.saveStatusText()).FontSize(12.5).TextColor(t.Danger)
	}
}

func (a *App) settingsView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(34).Gap(8).AlignItems(ui.Center).Children(func() {
		a.heading(c, a.messages().Settings()).Grow(1).MinWidth(0)
		if a.saveStatus != "" {
			pillBg := t.Surface
			pillText := t.TextMuted
			pillBorder := t.Border.Alpha(.7)
			switch a.saveStatus {
			case "saved":
				pillBg = t.Accent.Alpha(.12)
				pillText = t.Accent
				pillBorder = t.Accent.Alpha(.25)
			case "failed":
				pillBg = t.Danger.Alpha(.12)
				pillText = t.Danger
				pillBorder = t.Danger.Alpha(.30)
			}
			ui.Box(c).Padding(4, 10).Radius(999).Background(pillBg).Border(1, pillBorder).Shrink(0).Children(func() {
				ui.Text(c, a.saveStatusText()).FontSize(11.5).FontWeight(500).TextColor(pillText).MaxLines(1)
			})
		}
	})
	s := a.settingsDraft
	a.settingsSection(c, "break-schedule-settings", a.messages().BreakSchedule(), func() {
		work := float64(s.WorkMinutes)
		a.field(c, a.messages().WorkInterval(), func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Slider(c.Key("work-minutes"), &work, 5, 180).Step(1).Grow(1).MinWidth(0).Label(a.messages().WorkInterval()).OnChange(func() { s.WorkMinutes = int(work); a.changeSettings(s) })
				ui.Text(c, core.FormatDuration(int(work)*60, a.Engine.Locale())).Width(84).Shrink(0).FontFeatures("tnum").FontWeight(500).TextAlign(ui.End)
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
				ui.Text(c, core.FormatDuration(durations[int(index)], a.Engine.Locale())).Width(84).Shrink(0).FontFeatures("tnum").FontWeight(500).TextAlign(ui.End)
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
				ui.Text(c, a.messages().StrictBreakHelp()).FontSize(12.5).TextColor(t.TextMuted).Grow(1).MinWidth(0)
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
				ui.Button(c, a.messages().ResetRestBackgroundColor()).Radius(999).OnClick(func() {
					s.RestBackgroundColor = core.DefaultRestBackgroundColor
					a.changeSettings(s)
				})
			})
		}).FillWidth()
		ui.Field(c.Key("rest-background-presets"), "", func() {
			ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				for _, preset := range restColorPresets {
					p := preset
					selected := strings.EqualFold(s.RestBackgroundColor, p.hex)
					swatchColor := ui.Hex(p.hex)
					name := a.restColorName(p.key)
					outer := ui.ButtonBase(c.Key("preset-color-"+p.key)).Size(26, 26).Radius(13).Center().
						Label(name).Tooltip(name).Selected(selected).
						OnClick(func() {
							s.RestBackgroundColor = p.hex
							a.changeSettings(s)
						})
					if selected {
						outer.Border(2, t.Accent)
					} else if outer.Hovered() {
						outer.Border(1.5, t.TextMuted)
					} else {
						outer.Border(1, t.Border)
					}
					outer.Children(func() {
						ui.Box(c).Size(18, 18).Radius(9).Background(swatchColor).Border(1, t.Text.Alpha(.15))
					})
				}
			})
		}).FillWidth()
		a.field(c, a.messages().RestMessages(), func() {
			ui.TextArea(c.Key("rest-messages"), &s.RestMessages).FillWidth().Height(92).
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
				ui.Text(c, mygo.App.Version()).FontFeatures("tnum").FontWeight(500).MinWidth(0)
				ui.Button(c, a.messages().CheckForUpdates()).Radius(999).Shrink(0).OnClick(func() { a.checkForUpdates(true) })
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

func (a *App) restColorName(key string) string {
	switch key {
	case "forest":
		return a.messages().RestColorForest()
	case "midnight":
		return a.messages().RestColorMidnight()
	case "charcoal":
		return a.messages().RestColorCharcoal()
	case "mist":
		return a.messages().RestColorMist()
	case "parchment":
		return a.messages().RestColorParchment()
	default:
		return a.messages().RestColorBlack()
	}
}

// settingsSection draws a titled card whose fields share one aligned label column.
func (a *App) settingsSection(c *ui.Context, key, title string, fn func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().Gap(8).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() {
			a.subheading(c, title)
		})
		card := ui.Column(c).FillWidth().Padding(16).Radius(12).
			Background(cardSurface(t)).Border(1, cardBorder(t)).Role(ui.RoleGroup).Label(title)
		if !t.Dark {
			card.Shadow(0, 1, 3, 0, ui.RGBA(18, 32, 24, .04))
		}
		card.Children(func() {
			ui.Form(c, fn).FillWidth()
		})
	})
}

func (a *App) field(c *ui.Context, label string, fn func()) { ui.Field(c, label, fn).FillWidth() }
func (a *App) toggle(c *ui.Context, key, label string, value *bool, change func()) {
	ui.Field(c.Key(key), label, func() { ui.Switch(c.Key(key+"-switch"), value).OnChange(change) }).FillWidth()
}

func (a *App) remindersView(c *ui.Context) {
	t := c.Theme()
	reminders := a.Engine.ListReminders()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		a.heading(c, a.messages().Reminders()).Grow(1)
		ui.PrimaryButton(c, a.messages().AddReminder()).Radius(999).Shrink(0).Disabled(len(reminders) >= 20).OnClick(func() {
			a.draft = core.Reminder{IconKey: "bell", IntervalMinutes: 30, Enabled: true}
			a.intervalMinutes = 30
			a.page = "editor"
			a.errMsg = nil
		})
	})
	ui.Text(c, a.messages().ReminderIntervalHelp()).FontSize(12.5).TextColor(t.TextMuted)
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		for _, reminder := range reminders {
			r := reminder
			row := ui.Row(c.Key(r.ID)).FillWidth().Gap(14).Padding(14, 16).Radius(12).
				Background(cardSurface(t)).Border(1, cardBorder(t)).AlignItems(ui.Center)
			if !t.Dark {
				row.Shadow(0, 1, 3, 0, ui.RGBA(18, 32, 24, .04))
			}
			if row.Hovered() {
				row.Border(1, t.Accent.Alpha(.38))
			}
			row.Children(func() {
				iconBadge(c, r.DisplayIcon(), 38, 19, r.Enabled)
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					titleColor := t.Text
					if !r.Enabled {
						titleColor = t.TextMuted
					}
					ui.Text(c, r.Title).FontSize(14).FontWeight(600).TextColor(titleColor).MaxLines(2).Tooltip(r.Title)
					ui.Text(c, a.messages().ReminderSummary(core.FormatDuration(r.IntervalMinutes*60, a.Engine.Locale()), a.confirmationLabel(r.RequiresConfirmation))).
						FontSize(12).MaxLines(1).Tooltip(a.confirmationLabel(r.RequiresConfirmation)).TextColor(t.TextMuted)
				})
				enabled := r.Enabled
				ui.Switch(c.Key(r.ID+"-enabled"), &enabled).Shrink(0).Label(a.messages().ReminderEnabledLabel(r.Title)).OnChange(func() {
					r.Enabled = enabled
					a.act(func() error { _, err := a.Engine.SaveReminder(r); return err })
				})
				ui.Button(c.Key(r.ID+"-edit"), a.messages().Edit()).Radius(999).Shrink(0).Label(a.messages().ReminderEditLabel(r.Title)).OnClick(func() {
					a.draft = r
					a.intervalMinutes = float64(r.IntervalMinutes)
					a.page = "editor"
					a.errMsg = nil
				})
			})
		}
	})
	if len(reminders) == 0 {
		a.surfaceCard(c, "reminders-empty", func() {
			ui.Column(c).FillWidth().Padding(18, 12).Center().Gap(10).Children(func() {
				iconBadge(c, "bell", 44, 20, false)
				ui.Text(c, a.messages().RemindersEmpty()).TextColor(t.TextMuted)
			})
		})
	}
}

func (a *App) confirmationLabel(required bool) string {
	if required {
		return a.messages().ConfirmationRequired()
	}
	return a.messages().PassiveReminder()
}

func (a *App) editorView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		iconButton(c, "back", "back", a.messages().BackToReminders(), false).Size(32, 32).OnClick(func() { a.page = "reminders" })
		if a.draft.ID != "" {
			a.heading(c, a.messages().EditReminder())
		} else {
			a.heading(c, a.messages().AddReminder())
		}
	})
	selected := a.draft.DisplayIcon()
	a.surfaceCard(c, "editor-main", func() {
		a.field(c, a.messages().Icon(), func() {
			ui.Grid(c).Columns(7).Width(294).Gap(6).Children(func() {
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
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.TextInput(c.Key("reminder-title"), &a.draft.Title).FillWidth().Label(a.messages().Title()).Placeholder(a.messages().EditorTitlePlaceholder())
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					ui.Textf(c, "%d/40", utf8.RuneCountInString(a.draft.Title)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
				})
			})
		})
		a.field(c, a.messages().Content(), func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.TextArea(c.Key("reminder-content"), &a.draft.Content).FillWidth().Height(68).Label(a.messages().Content()).Placeholder(a.messages().EditorContentPlaceholder())
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					ui.Textf(c, "%d/160", utf8.RuneCountInString(a.draft.Content)).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
				})
			})
		})
	})
	a.surfaceCard(c, "editor-schedule", func() {
		ui.Form(c, func() {
			a.field(c, a.messages().IntervalMinutes(), func() {
				ui.NumberInput(c.Key("reminder-interval"), &a.intervalMinutes, 1, 240, 1).Label(a.messages().IntervalMinutes()).Description(a.messages().EditorIntervalHelp())
			})
			a.toggle(c, "confirmation", a.messages().ConfirmationRequired(), &a.draft.RequiresConfirmation, func() {})
			a.toggle(c, "reminder-enabled", a.messages().Enabled(), &a.draft.Enabled, func() {})
		}).FillWidth()
		minutes := a.intervalMinutes
		if a.draft.RequiresConfirmation && minutes > 0 && minutes < 5 {
			ui.Text(c, a.messages().ReminderHighFrequencyHelp()).FontSize(12.5).TextColor(t.Warning)
		}
	})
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
	t := c.Theme()
	candidate, hint := a.editorCandidate()
	ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(12, 24).Background(t.Background).BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(.8)).Shrink(0).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(640).Gap(8).Children(func() {
			if a.errorText() != "" {
				ui.Text(c, a.errorText()).FontSize(12.5).TextColor(t.Danger)
			} else if hint != "" {
				ui.Text(c, hint).FontSize(12.5).TextColor(t.TextMuted)
			}
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.PrimaryButton(c, a.messages().Save()).Radius(999).Disabled(hint != "").OnClick(func() {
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
					ui.Button(c, a.messages().DeleteReminder()).Radius(999).TextColor(t.Danger).OnClick(func() { a.askDelete = true })
				}
			})
		})
	})
}

func (a *App) activityView(c *ui.Context) {
	t := c.Theme()
	rangeIndex := 0
	if a.days == 7 {
		rangeIndex = 1
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
		a.heading(c, a.messages().Statistics()).Grow(1).MinWidth(120)
		ui.Segmented(c.Key("statistics-range"), &rangeIndex, a.messages().Today(), a.messages().Last7Days()).
			Shrink(0).Label(a.messages().StatisticsRange()).OnChange(func() {
			if rangeIndex == 1 {
				a.days = 7
			} else {
				a.days = 1
			}
		})
	})

	summary := a.Engine.Summary(a.days)
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() { a.subheading(c, a.messages().BreakActivity()) })
		a.metrics(c, [][2]string{
			{strconv.Itoa(summary.CompletedCount), a.messages().Completed()},
			{core.FormatDuration(int(summary.RestSeconds), a.Engine.Locale()), a.messages().RestTime()},
			{strconv.Itoa(summary.SkippedCount), a.messages().Skipped()},
			{strconv.Itoa(summary.InterruptedCount), a.messages().Interrupted()},
		}, true)
		if summary.TotalCount == 0 {
			ui.Text(c, a.messages().RestActivityEmpty()).FontSize(12.5).TextColor(t.TextMuted)
		}
		if a.days == 7 && summary.RestSeconds > 0 {
			a.surfaceCard(c, "daily-rest-card", func() {
				ui.Text(c, a.messages().DailyRestTime()).FontSize(13.5).FontWeight(600)
				dailyRestChart(c, summary.Days, a.Engine.Locale())
			})
		}
	})

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() { a.subheading(c, a.messages().ReminderActivity()) })
		rate := "—"
		if summary.CompletionRate != nil {
			rate = fmt.Sprintf("%.0f%%", *summary.CompletionRate*100)
		}
		a.metrics(c, [][2]string{
			{strconv.Itoa(summary.ReminderCount), a.messages().RemindersLabel()},
			{strconv.Itoa(summary.ConfirmationCount), a.messages().Confirmed()},
			{rate, a.messages().CompletionRate()},
		}, false)
		if len(summary.ByReminder) == 0 {
			ui.Text(c, a.messages().ReminderActivityEmpty()).FontSize(12.5).TextColor(t.TextMuted)
		} else {
			a.surfaceCard(c, "reminder-activity-list", func() {
				for i, r := range summary.ByReminder {
					if i > 0 {
						ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(.6))
					}
					ui.Row(c.Key(r.ReminderID)).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r.ReminderTitle).FontSize(13.5).FontWeight(500).Grow(1).MinWidth(0).MaxLines(2).Tooltip(r.ReminderTitle)
						value := a.messages().Passive()
						badgeBg := t.Surface
						badgeText := t.TextMuted
						if r.CompletionRate != nil {
							value = fmt.Sprintf("%d/%d", r.ConfirmationCount, r.ConfirmationRequiredCount)
							badgeBg = t.Accent.Alpha(.12)
							badgeText = t.Accent
						}
						ui.Box(c).Padding(3, 10).Radius(999).Background(badgeBg).Shrink(0).Children(func() {
							ui.Textf(c, "%d · %s", r.ReminderCount, value).FontSize(12).FontFeatures("tnum").FontWeight(500).TextColor(badgeText).MaxLines(1)
						})
					})
				}
			})
		}
	})
}

func (a *App) metrics(c *ui.Context, values [][2]string, emphasizeFirst bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Stretch).Children(func() {
		for i, v := range values {
			card := ui.Column(c).Basis(110).MinWidth(104).Grow(1).Padding(14).Gap(6).Radius(12).
				Background(cardSurface(t)).Border(1, cardBorder(t)).Role(ui.RoleGroup).Label(v[1])
			if !t.Dark {
				card.Shadow(0, 1, 3, 0, ui.RGBA(18, 32, 24, .04))
			}
			card.Children(func() {
				val := ui.Text(c, v[0]).FontSize(22).FontWeight(700).FontFeatures("tnum").MinWidth(0).MaxLines(1).Tooltip(v[0])
				if emphasizeFirst && i == 0 && v[0] != "0" {
					val.TextColor(t.Accent)
				}
				ui.Text(c, v[1]).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
			})
		}
	})
}

func (a *App) restView(c *ui.Context) {
	color := ui.Hex(a.Engine.Settings.RestBackgroundColor)
	theme := restTheme(color)
	c.SetTheme(theme)
	progress := float64(a.Engine.State.RemainingSeconds) / float64(max(1, a.Engine.Settings.RestSeconds))

	ui.Column(c).Fill().Padding(32).Center().Gap(22).Children(func() {
		ui.Text(c, a.Engine.RestMessage()).FontSize(22).FontWeight(500).LetterSpacing(0.4).
			TextColor(theme.Text.Alpha(.88)).MaxWidthPercent(100).TextAlign(ui.Center)

		restAtmosphereRing(c, progress, theme, func() {
			ui.Text(c, core.FormatCountdown(a.Engine.State.RemainingSeconds)).
				FontSize(68).FontWeight(600).FontFeatures("tnum").LetterSpacing(-2).MaxLines(1)
			if a.Engine.State.Status == "paused" {
				ui.Box(c).Padding(4, 12).Radius(999).Background(theme.Surface).Border(1, theme.Border).Children(func() {
					ui.Text(c, a.messages().Paused()).FontSize(12).FontWeight(600).TextColor(theme.TextMuted)
				})
			}
		})

		if a.Engine.State.Status == "paused" {
			ui.Button(c, a.messages().ResumeTimer()).Radius(999).OnClick(func() { a.Engine.Resume(); a.requestSync() })
		}

		if a.Engine.Settings.RestPolicy == "forced" {
			ui.Button(c, a.messages().EmergencyExit()).Radius(999).OnClick(func() { a.askExit = true; a.requestSync() })
		} else {
			ui.Row(c).Gap(10).Wrap().Center().Children(func() {
				ui.Button(c, a.messages().PostponeRest()).Radius(999).Disabled(!a.Engine.CanPostponeActiveRest()).OnClick(func() { a.act(a.Engine.PostponeActiveRest) })
				ui.Button(c, a.messages().SkipBreak()).Radius(999).OnClick(func() { a.act(func() error { return a.Engine.EndRest(false) }) })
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

func (a *App) alertView(c *ui.Context) {
	t := appTheme(c)
	c.SetTheme(t)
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
	opaqueFallback := runtime.GOOS == "windows" && !a.alertComposited
	if opaqueFallback {
		c.Root().Background(cardSurface(t))
	} else {
		container.Padding(8)
	}
	container.Children(func() {
		surface := cardSurface(t)
		border := t.Border
		if t.Dark {
			border = t.Text.Alpha(.18)
		}
		row := ui.Row(c).FillWidth().MinHeight(72).Padding(12, 14).Gap(12).Radius(36).
			Border(1, border).Background(surface).AlignItems(ui.Center)
		if opaqueFallback {
			row.Fill().Radius(0)
		} else {
			shadowAlpha := float32(.22)
			if t.Dark {
				shadowAlpha = .34
			}
			row.Shadow(0, 1, 6, 0, ui.RGBA(0, 0, 0, shadowAlpha)).
				InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, .14))
		}
		if alert.Kind == "pre-rest" && alert.Deadline > 0 {
			remaining := float32(alert.Deadline - a.Engine.Now().Unix())
			frac := clamp01(float64(remaining) / 30.0)
			row.DrawOver(func(p *ui.Painter, r ui.Rect) {
				inset := float32(36)
				usable := r.W - inset*2
				if usable <= 8 {
					return
				}
				y := r.Y + r.H - 3
				p.Fill(ui.Rect{X: r.X + inset, Y: y, W: usable, H: 2}, t.Border.Alpha(.5), 1)
				if frac > 0.01 {
					p.Fill(ui.Rect{X: r.X + inset, Y: y, W: usable * frac, H: 2}, t.Accent, 1)
				}
			})
		}
		row.Children(func() {
			iconBadge(c, alert.Icon, 36, 18, true)
			ui.Text(c, message).FontSize(13.5).FontWeight(500).LineHeight(1.3).Grow(1).MinWidth(0).MaxLines(2).Tooltip(message)
			if alert.Kind == "pre-rest" {
				ui.Button(c, a.messages().PostponeRest()).Radius(999).Disabled(!a.Engine.CanPostponeRest()).OnClick(func() {
					a.Engine.PostponeRest()
					a.requestSync()
				})
				iconButton(c, "close-alert", "close", a.messages().Close(), false).Size(32, 32).Radius(999).OnClick(func() { a.act(a.Engine.DismissVisibleAlert) })
			} else if alert.Kind == "reminder" && alert.RequiresConfirmation {
				ui.Button(c, a.messages().Snooze()).Radius(999).Label(a.messages().SnoozeHelp()).OnClick(func() {
					id := alert.OccurrenceID
					a.act(func() error { return a.Engine.SnoozeAlert(id) })
				})
				ui.PrimaryButton(c, a.messages().Complete()).Radius(999).OnClick(func() { id := alert.OccurrenceID; a.act(func() error { return a.Engine.FinishAlert(id, "completed") }) })
			} else {
				iconButton(c, "close-alert", "close", a.messages().Close(), false).Size(32, 32).Radius(999).OnClick(func() { a.act(a.Engine.DismissVisibleAlert) })
			}
		})
	})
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
