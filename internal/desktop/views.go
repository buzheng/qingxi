package desktop

import (
	"fmt"
	"math"
	"runtime"
	"slices"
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
	a.applyAppChrome(c)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			a.contentTopBar(c)
			ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				top := pageTopPadding(c)
				if a.page == "settings" || a.page == "breaks" {
					pageContainer(c, top, 14, func() { a.settingsHeader(c) })
					top = 4
				}
				ui.Scroll(c.Key(a.page)).FillWidth().Grow(1).MinHeight(0).Children(func() {
					pageContainer(c, top, 28, func() {
						if msg := a.errorText(); msg != "" && a.page != "editor" {
							a.errorBanner(c, msg)
						}
						switch a.page {
						case "settings":
							a.generalSettings(c)
						case "breaks":
							a.breakSettings(c)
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
	if !a.askDelete {
		return
	}
	m := a.messages()
	if ui.AlertDialog(c, &a.askDelete, m.DeleteReminder(), m.DeleteReminderMessage(), m.Cancel(), m.Delete()) == 1 {
		a.finishEdit(a.Engine.DeleteReminder(a.draft.ID))
	}
}

func (a *App) errorBanner(c *ui.Context, msg string) {
	t := c.Theme()
	ui.Row(c.Key("error-banner")).FillWidth().Padding(10, 14).Gap(10).Radius(t.Radius).
		Background(t.Danger.Alpha(.10)).Border(1, t.Danger.Alpha(.32)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg).FontSize(13).TextColor(t.Danger).Grow(1).MinWidth(0).Role(ui.RoleAlert)
		pillButton(c, a.messages().DismissError()).Shrink(0).OnClick(func() { a.errMsg = nil })
	})
}

func controlRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center)
}

func pillButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).Radius(999)
}

func heading(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(22).FontWeight(700).LetterSpacing(-0.3).Role(ui.RoleHeading).Level(1)
}

func subheading(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(c.Theme().TextMuted).Role(ui.RoleHeading).Level(2)
}

func (a *App) cardStyle(c *ui.Context, card ui.Element, shadow float32) ui.Element {
	t := c.Theme()
	card.Radius(12).Background(a.panelSurface(c)).Border(1, cardBorder(t))
	if !t.Dark {
		card.Shadow(0, 1, 3, 0, ui.RGBA(18, 32, 24, shadow))
	}
	return card
}

func (a *App) surfaceCard(c *ui.Context, key string, fn func()) {
	a.cardStyle(c, ui.Column(c.Key(key)), .05).FillWidth().Padding(16).Gap(12).Children(fn)
}

func (a *App) resume() {
	a.Engine.Resume()
	a.requestSync()
}

func (a *App) homeView(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	e := a.Engine
	waiting := e.State.Status == core.StatusOutsideSchedule
	accent := statusColor(t, e.State.Status)

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		heading(c, m.Home()).Grow(1).MinWidth(0)
	})

	hero := ui.Column(c.Key("home-hero")).FillWidth().Padding(24, 24, 22, 24).Gap(18).Center().Radius(16).
		Background(a.panelSurface(c)).Border(1, cardBorder(t))
	if !t.Dark {
		hero.Shadow(0, 2, 10, 0, ui.RGBA(18, 32, 24, .06))
	}
	plan := m.HomePlan(core.FormatDuration(e.Settings.WorkMinutes*60, e.Locale()), core.FormatDuration(e.Settings.RestSeconds, e.Locale()))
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
					ui.Text(c, m.ResumeAt(time.Unix(*e.State.PauseUntil, 0).Local().Format("01-02 15:04"))).
						FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted).MaxLines(1)
				}
			})
			ui.Box(c).Padding(5, 12).Radius(999).Background(t.Surface).Border(1, t.Border.Alpha(.7)).Children(func() {
				ui.Text(c, plan).
					FontSize(12).TextColor(t.TextMuted).MaxLines(1)
			})
		} else {
			ui.Column(c).Padding(24, 16).Center().Gap(12).Children(func() {
				iconBadge(c, "moon", 52, 24, false)
				ui.Text(c, a.status()).FontSize(17).FontWeight(600).TextColor(t.Text)
				ui.Text(c, plan).
					FontSize(12.5).TextColor(t.TextMuted)
			})
		}

		ui.Row(c).Gap(8).Wrap().Center().Children(func() {
			ui.PrimaryButton(c, m.RestNow()).Radius(999).Disabled(e.HasRest()).OnClick(a.action(a.startRest))
			if e.State.Status == "paused" {
				pillButton(c, m.ResumeTimer()).OnClick(a.resume)
			} else if !waiting {
				pillButton(c, m.PauseBreaks()).Tooltip(m.PauseBreaksHelp()).Disabled(e.State.Status == "stopped").OnClick(func() {
					e.Pause(0, false)
					a.requestSync()
				})
				ui.MenuButton(c.Key("pause-menu"), m.PauseFor(), func(menu *ui.Menu) {
					options := []struct {
						label    string
						seconds  int64
						tomorrow bool
					}{
						{m.PauseThirtyMinutes(), 1800, false}, {m.PauseOneHour(), 3600, false},
						{m.PauseTwoHours(), 7200, false}, {m.UntilTomorrow(), 0, true}, {m.Indefinitely(), 0, false},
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
				pillButton(c, m.RestartTimer()).OnClick(a.action(e.StartWork))
			}
		})
	})

	today := e.Summary(1)
	ui.Row(c.Key("home-today-strip")).FillWidth().Padding(12, 16).Gap(10).Radius(12).
		Background(a.panelSurface(c)).Border(1, cardBorder(t)).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent.Alpha(.75)).Shrink(0)
		ui.Text(c, m.HomeTodaySummary(today.CompletedCount, core.FormatDuration(int(today.RestSeconds), e.Locale()))).
			FontSize(12.5).FontFeatures("tnum").TextColor(t.TextMuted).Grow(1).MinWidth(0).MaxLines(1)
	})

	if a.saveStatus == "failed" {
		ui.Text(c, a.saveStatusText()).FontSize(12.5).TextColor(t.Danger)
	}
}

func (a *App) settingsHeader(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	ui.Row(c).FillWidth().Height(34).Gap(8).AlignItems(ui.Center).Children(func() {
		title := m.Settings()
		if a.page == "breaks" {
			title = m.Breaks()
		}
		heading(c, title).Shrink(0)
		if a.saveStatus != "" {
			bg, ink, border := t.Surface, t.TextMuted, t.Border.Alpha(.7)
			switch a.saveStatus {
			case "saved":
				bg, ink, border = t.Accent.Alpha(.12), t.Accent, t.Accent.Alpha(.25)
			case "failed":
				bg, ink, border = t.Danger.Alpha(.12), t.Danger, t.Danger.Alpha(.30)
			}
			ui.Box(c).Padding(4, 10).Radius(999).Background(bg).Border(1, border).Shrink(0).Children(func() {
				ui.Text(c, a.saveStatusText()).FontSize(11.5).FontWeight(500).TextColor(ink).MaxLines(1)
			})
		}
	})
}

func (a *App) breakSettings(c *ui.Context) {
	m, t := a.messages(), c.Theme()
	s := a.settingsDraft
	save := func() { a.changeSettings(s) }
	a.settingsSection(c, "break-schedule-settings", m.BreakSchedule(), func() {
		slider := func(key, label string, value, lo, hi, seconds int, apply func(int)) {
			pos := float64(value)
			field(c, label, func() {
				controlRow(c).Children(func() {
					ui.Slider(c.Key(key), &pos, float64(lo), float64(hi)).Step(1).Grow(1).MinWidth(0).Label(label).OnChange(func() {
						apply(int(pos))
						save()
					})
					ui.Text(c, core.FormatDuration(seconds, a.Engine.Locale())).Width(84).Shrink(0).FontFeatures("tnum").FontWeight(500).TextAlign(ui.End)
				})
			})
		}
		slider("work-minutes", m.WorkInterval(), s.WorkMinutes, 5, 180, s.WorkMinutes*60, func(v int) { s.WorkMinutes = v })
		durations := core.RestDurations()
		slider("rest-duration", m.BreakDuration(), slices.Index(durations, s.RestSeconds), 0, len(durations)-1, s.RestSeconds, func(i int) { s.RestSeconds = durations[i] })
		a.scheduleSettings(c)
	})
	a.settingsSection(c, "break-behavior-settings", m.BreakBehavior(), func() {
		setColor := func(hex string) { s.RestBackgroundColor = hex; save() }
		withHelp := func(key, label, help string, value *bool, change func()) {
			field(c.Key(key), label, func() {
				controlRow(c).Children(func() {
					ui.Switch(c.Key(key+"-switch"), value).Description(help).OnChange(change)
					ui.Text(c, help).FontSize(12.5).TextColor(t.TextMuted).Grow(1).MinWidth(0)
				})
			})
		}
		forced := s.RestPolicy == "forced"
		withHelp("strict", m.StrictBreaks(), m.StrictBreakHelp(), &forced, func() { s.SetStrict(forced); save() })
		withHelp("smart-pause", m.SmartPause(), m.SmartPauseHelp(), &s.SmartPauseEnabled, save)
		toggle(c, "sound", m.Sound(), &s.SoundEnabled, save)
		field(c.Key("rest-background-field"), m.RestBackgroundColor(), func() {
			color := ui.Hex(s.RestBackgroundColor)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.ColorWell(c.Key("rest-background-color"), &color).Label(m.RestBackgroundColor()).OnChange(func() {
					setColor(fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B))
				})
				pillButton(c, m.ResetRestBackgroundColor()).OnClick(func() {
					setColor(core.DefaultRestBackgroundColor)
				})
			})
		})
		field(c.Key("rest-background-presets"), "", func() {
			ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				for _, p := range []struct{ hex, key, label string }{
					{core.DefaultRestBackgroundColor, "black", m.RestColorBlack()},
					{"#0f1a16", "forest", m.RestColorForest()},
					{"#111827", "midnight", m.RestColorMidnight()},
					{"#1c1917", "charcoal", m.RestColorCharcoal()},
					{"#e7f0ec", "mist", m.RestColorMist()},
					{"#f6f3ec", "parchment", m.RestColorParchment()},
				} {
					selected := strings.EqualFold(s.RestBackgroundColor, p.hex)
					swatchColor := ui.Hex(p.hex)
					outer := ui.ButtonBase(c.Key("preset-color-"+p.key)).Size(26, 26).Radius(13).Center().
						Label(p.label).Tooltip(p.label).Selected(selected).
						OnClick(func() {
							setColor(p.hex)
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
		})
		field(c, m.RestMessages(), func() {
			ui.TextArea(c.Key("rest-messages"), &s.RestMessages).FillWidth().Height(92).
				Label(m.RestMessages()).Placeholder(m.RestMessagesPlaceholder()).
				OnChange(save)
		})
	})
}

func (a *App) generalSettings(c *ui.Context) {
	m := a.messages()
	s := a.settingsDraft
	save := func() { a.changeSettings(s) }
	a.settingsSection(c, "general-settings", m.GeneralSettings(), func() {
		choice := func(key, label string, value *string, options, labels []string) {
			selected := labels[slices.Index(options, *value)]
			field(c, label, func() {
				ui.Select(c.Key(key), &selected, labels).Width(180).Label(label).OnChange(func() {
					*value = options[slices.Index(labels, selected)]
					save()
				})
			})
		}
		tags := append([]string{"system"}, locales.Catalog.Languages()...)
		labels := []string{m.LanguageSystem()}
		for _, tag := range tags[1:] {
			labels = append(labels, locales.In(tag).LanguageName())
		}
		choice("language", m.Language(), &s.Language, tags, labels)
		choice("theme", m.Appearance(), &s.Theme, core.Themes, []string{m.LanguageSystem(), m.ThemeLight(), m.ThemeDark()})
		if vibrancyAvailable(c) {
			toggle(c, "transparency", m.TransparencyEffects(), &s.TransparencyEnabled, save)
		} else {
			field(c.Key("transparency"), m.TransparencyEffects(), func() {
				controlRow(c).Children(func() {
					off := false
					ui.Switch(c.Key("transparency-switch"), &off).Disabled(true)
					ui.Text(c, m.TransparencyDisabled()).FontSize(12).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0)
				})
			})
		}
		toggle(c, "autostart", m.LaunchAtLogin(), &s.AutoStart, save)
		if runtime.GOOS != "windows" {
			toggle(c, "tray-countdown", m.MenuBarCountdown(), &s.ShowTrayCountdown, save)
		}
	})
	a.settingsSection(c, "about-settings", m.AboutAndUpdates(), func() {
		field(c, m.CurrentVersion(), func() {
			controlRow(c).Children(func() {
				ui.Text(c, mygo.App.Version()).FontFeatures("tnum").FontWeight(500).MinWidth(0)
				pillButton(c, m.CheckForUpdates()).Shrink(0).OnClick(func() { a.checkForUpdates(true) })
			})
		})
		toggle(c, "auto-check-updates", m.AutoCheckUpdates(), &s.AutoCheckUpdates, save)
	})
}

// settingsSection draws a titled card whose fields share one aligned label column.
func (a *App) settingsSection(c *ui.Context, key, title string, fn func()) {
	ui.Column(c.Key(key)).FillWidth().Gap(8).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() {
			subheading(c, title)
		})
		card := a.cardStyle(c, ui.Column(c), .04).FillWidth().Padding(16).Role(ui.RoleGroup).Label(title)
		card.Children(func() {
			ui.Form(c, fn).FillWidth()
		})
	})
}

func field(c *ui.Context, label string, fn func()) { ui.Field(c, label, fn).FillWidth() }
func toggle(c *ui.Context, key, label string, value *bool, change func()) {
	field(c.Key(key), label, func() { ui.Switch(c.Key(key+"-switch"), value).OnChange(change) })
}

func (a *App) remindersView(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	reminders := a.Engine.ListReminders()
	edit := func(r core.Reminder) {
		a.draft, a.intervalMinutes = r, float64(r.IntervalMinutes)
		a.page, a.errMsg = "editor", nil
	}
	controlRow(c).Children(func() {
		heading(c, m.Reminders()).Grow(1)
		ui.PrimaryButton(c, m.AddReminder()).Radius(999).Shrink(0).Disabled(len(reminders) >= 20).OnClick(func() {
			edit(core.Reminder{IconKey: "bell", IntervalMinutes: 30, Enabled: true})
		})
	})
	ui.Text(c, m.ReminderIntervalHelp()).FontSize(12.5).TextColor(t.TextMuted)
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		for _, r := range reminders {
			row := a.cardStyle(c, ui.Row(c.Key(r.ID)), .04).FillWidth().Gap(14).Padding(14, 16).AlignItems(ui.Center)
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
					confirmation := m.PassiveReminder()
					if r.RequiresConfirmation {
						confirmation = m.ConfirmationRequired()
					}
					ui.Text(c, m.ReminderSummary(core.FormatDuration(r.IntervalMinutes*60, a.Engine.Locale()), confirmation)).
						FontSize(12).MaxLines(1).Tooltip(confirmation).TextColor(t.TextMuted)
				})
				ui.Switch(c.Key(r.ID+"-enabled"), &r.Enabled).Shrink(0).Label(m.ReminderEnabledLabel(r.Title)).OnChange(func() {
					a.act(func() error { _, err := a.Engine.SaveReminder(r); return err })
				})
				pillButton(c.Key(r.ID+"-edit"), m.Edit()).Shrink(0).Label(m.ReminderEditLabel(r.Title)).OnClick(func() {
					edit(r)
				})
			})
		}
	})
	if len(reminders) == 0 {
		a.surfaceCard(c, "reminders-empty", func() {
			ui.Column(c).FillWidth().Padding(18, 12).Center().Gap(10).Children(func() {
				iconBadge(c, "bell", 44, 20, false)
				ui.Text(c, m.RemindersEmpty()).TextColor(t.TextMuted)
			})
		})
	}
}

func (a *App) editorView(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		iconButton(c, "back", "back", m.BackToReminders(), false).Size(32, 32).OnClick(func() { a.page = "reminders" })
		title := m.AddReminder()
		if a.draft.ID != "" {
			title = m.EditReminder()
		}
		heading(c, title)
	})
	selected := a.draft.DisplayIcon()
	a.surfaceCard(c, "editor-main", func() {
		field(c, m.Icon(), func() {
			ui.Grid(c).Columns(7).Width(294).Gap(6).Children(func() {
				labels := map[string]string{
					"bell":           m.IconBell(),
					"monitorOff":     m.IconMonitorOff(),
					"personStanding": m.IconPersonStanding(),
					"accessibility":  m.IconAccessibility(),
					"footprints":     m.IconFootprints(),
					"mountain":       m.IconMountain(),
					"wind":           m.IconWind(),
					"heartPulse":     m.IconHeartPulse(),
					"hand":           m.IconHand(),
					"pill":           m.IconPill(),
					"apple":          m.IconApple(),
					"moon":           m.IconMoon(),
					"blink":          m.PresetBlinkTitle(),
					"water":          m.PresetWaterTitle(),
				}
				for _, k := range core.IconKeys {
					iconButton(c, "icon-"+k, k, labels[k], selected == k).Selected(selected == k).OnClick(func() {
						a.draft.IconKey = k
						a.draft.IconCustomized = true
					})
				}
			})
		})
		textField := func(label string, value *string, limit int, input func(*string) ui.Element) {
			field(c, label, func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					input(value).FillWidth().Label(label)
					ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
						ui.Textf(c, "%d/%d", utf8.RuneCountInString(*value), limit).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
					})
				})
			})
		}
		textField(m.Title(), &a.draft.Title, 40, func(value *string) ui.Element {
			return ui.TextInput(c.Key("reminder-title"), value).Placeholder(m.EditorTitlePlaceholder())
		})
		textField(m.Content(), &a.draft.Content, 160, func(value *string) ui.Element {
			return ui.TextArea(c.Key("reminder-content"), value).Height(68).Placeholder(m.EditorContentPlaceholder())
		})
	})
	a.surfaceCard(c, "editor-schedule", func() {
		ui.Form(c, func() {
			field(c, m.IntervalMinutes(), func() {
				ui.NumberInput(c.Key("reminder-interval"), &a.intervalMinutes, 1, 240, 1).Label(m.IntervalMinutes()).Description(m.EditorIntervalHelp())
			})
			toggle(c, "confirmation", m.ConfirmationRequired(), &a.draft.RequiresConfirmation, func() {})
			toggle(c, "reminder-enabled", m.Enabled(), &a.draft.Enabled, func() {})
		}).FillWidth()
		minutes := a.intervalMinutes
		if a.draft.RequiresConfirmation && minutes > 0 && minutes < 5 {
			ui.Text(c, m.ReminderHighFrequencyHelp()).FontSize(12.5).TextColor(t.Warning)
		}
	})
}

func (a *App) editorCandidate() (core.Reminder, string) {
	m := a.messages()
	candidate := a.draft
	minutes := a.intervalMinutes
	candidate.IntervalMinutes = 0
	if minutes >= 1 && minutes <= 240 && math.Trunc(minutes) == minutes {
		candidate.IntervalMinutes = int(minutes)
	}
	if err := candidate.Validate(); err != nil {
		titleLength := utf8.RuneCountInString(strings.TrimSpace(candidate.Title))
		switch {
		case titleLength == 0:
			return candidate, m.EditorTitleRequired()
		case titleLength > 40:
			return candidate, m.EditorTitleTooLong()
		case utf8.RuneCountInString(candidate.Content) > 160:
			return candidate, m.EditorContentTooLong()
		case candidate.IntervalMinutes == 0:
			return candidate, m.EditorIntervalInvalid()
		default:
			return candidate, locales.ErrorText(a.Engine.Locale(), err)
		}
	}
	return candidate, ""
}

func (a *App) finishEdit(err error) {
	if err == nil {
		a.page = "reminders"
	}
	a.errMsg = err
	a.requestSync()
}

func (a *App) editorActions(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	candidate, hint := a.editorCandidate()
	ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(12, 24).BorderWidth(1, 0, 0, 0).BorderColor(t.Border.Alpha(.8)).Shrink(0).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(640).Gap(8).Children(func() {
			if msg := a.errorText(); msg != "" {
				ui.Text(c, msg).FontSize(12.5).TextColor(t.Danger)
			} else if hint != "" {
				ui.Text(c, hint).FontSize(12.5).TextColor(t.TextMuted)
			}
			controlRow(c).Children(func() {
				ui.PrimaryButton(c, m.Save()).Radius(999).Disabled(hint != "").OnClick(func() {
					_, err := a.Engine.SaveReminder(candidate)
					a.finishEdit(err)
				})
				if a.draft.ID != "" {
					ui.Spacer(c)
					pillButton(c, m.DeleteReminder()).TextColor(t.Danger).OnClick(func() { a.askDelete = true })
				}
			})
		})
	})
}

func (a *App) activityView(c *ui.Context) {
	m := a.messages()
	t := c.Theme()
	ranges := []int{1, 7, 30}
	rangeIndex := slices.Index(ranges, a.days)
	controlRow(c).Wrap().Children(func() {
		heading(c, m.Statistics()).Grow(1).MinWidth(120)
		ui.Segmented(c.Key("statistics-range"), &rangeIndex, m.Today(), m.Last7Days(), m.Last30Days()).
			Shrink(0).Label(m.StatisticsRange()).OnChange(func() {
			a.days = ranges[rangeIndex]
		})
	})

	summary := a.Engine.Summary(a.days)
	seconds := summary.RestSeconds
	duration := core.FormatDuration(int(seconds), a.Engine.Locale())
	if a.days == 30 && seconds >= 60 {
		duration = fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() { subheading(c, m.BreakActivity()) })
		a.metrics(c, [][2]string{
			{strconv.Itoa(summary.CompletedCount), m.Completed()},
			{duration, m.RestTime()},
			{strconv.Itoa(summary.SkippedCount), m.Skipped()},
			{strconv.Itoa(summary.InterruptedCount), m.Interrupted()},
		}, true)
		if summary.TotalCount == 0 {
			ui.Text(c, m.RestActivityEmpty()).FontSize(12.5).TextColor(t.TextMuted)
		}
		if a.days > 1 && summary.RestSeconds > 0 {
			a.surfaceCard(c, "daily-rest-card", func() {
				ui.Text(c, m.DailyRestTime()).FontSize(13.5).FontWeight(600)
				dailyRestChart(c, summary.Days, a.Engine.Locale())
			})
		}
	})

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Box(c).Padding(0, 4).Children(func() { subheading(c, m.ReminderActivity()) })
		rate := "—"
		if summary.CompletionRate != nil {
			rate = fmt.Sprintf("%.0f%%", *summary.CompletionRate*100)
		}
		a.metrics(c, [][2]string{
			{strconv.Itoa(summary.ReminderCount), m.RemindersLabel()},
			{strconv.Itoa(summary.ConfirmationCount), m.Confirmed()},
			{rate, m.CompletionRate()},
		}, false)
		if len(summary.ByReminder) == 0 {
			ui.Text(c, m.ReminderActivityEmpty()).FontSize(12.5).TextColor(t.TextMuted)
		} else {
			a.surfaceCard(c, "reminder-activity-list", func() {
				for i, r := range summary.ByReminder {
					if i > 0 {
						ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(.6))
					}
					ui.Row(c.Key(r.ReminderID)).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r.ReminderTitle).FontSize(13.5).FontWeight(500).Grow(1).MinWidth(0).MaxLines(2).Tooltip(r.ReminderTitle)
						value := m.Passive()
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
	columns := len(values)
	if width, _ := c.Size(); columns == 4 && width < 820 {
		columns = 2
	}
	ui.Grid(c).FillWidth().Gap(10).Columns(columns).Children(func() {
		for i, v := range values {
			card := a.cardStyle(c, ui.Column(c), .04).MinWidth(0).Padding(14).Gap(6).Role(ui.RoleGroup).Label(v[1])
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
	e := a.Engine
	m := e.Messages()
	color := ui.Hex(e.Settings.RestBackgroundColor)
	theme := restTheme(color)
	c.SetTheme(theme)
	progress := float64(e.State.RemainingSeconds) / float64(max(1, e.Settings.RestSeconds))

	ui.Column(c).Fill().Padding(32).Center().Gap(22).Children(func() {
		ui.Text(c, e.RestMessage()).FontSize(22).FontWeight(500).LetterSpacing(0.4).
			TextColor(theme.Text.Alpha(.88)).MaxWidthPercent(100).TextAlign(ui.Center)

		restAtmosphereRing(c, progress, theme, func() {
			ui.Text(c, core.FormatCountdown(e.State.RemainingSeconds)).
				FontSize(68).FontWeight(600).FontFeatures("tnum").LetterSpacing(-2).MaxLines(1)
			if e.State.Status == "paused" {
				ui.Box(c).Padding(4, 12).Radius(999).Background(theme.Surface).Border(1, theme.Border).Children(func() {
					ui.Text(c, m.Paused()).FontSize(12).FontWeight(600).TextColor(theme.TextMuted)
				})
			}
		})

		if e.State.Status == "paused" {
			pillButton(c, m.ResumeTimer()).OnClick(a.resume)
		}

		if e.Settings.RestPolicy == "forced" {
			pillButton(c, m.EmergencyExit()).OnClick(func() { a.askExit = true; a.requestSync() })
		} else {
			ui.Row(c).Gap(10).Wrap().Center().Children(func() {
				pillButton(c, m.PostponeRest()).Disabled(!e.CanPostponeActiveRest()).OnClick(a.action(e.PostponeActiveRest))
				pillButton(c, m.SkipBreak()).OnClick(a.action(func() error { return e.EndRest(false) }))
			})
		}
		if msg := a.errorText(); msg != "" {
			ui.Text(c, msg).TextColor(theme.Text)
		}
	})
	if a.askExit && ui.AlertDialog(c, &a.askExit, m.EmergencyExit(), m.EmergencyExitMessage(), m.KeepResting(), m.EndBreak()) == 1 {
		a.act(func() error { return e.EndRest(true) })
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
	m := a.messages()
	message := alert.Message
	if alert.Kind == "pre-rest" {
		message = a.Engine.PreRestNotice()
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
		if alert.Kind == "pre-rest" && !alert.Deadline.IsZero() {
			reduceMotion := c.Preferences().ReduceMotion
			row.DrawOver(func(p *ui.Painter, r ui.Rect) {
				inset := float32(36)
				usable := r.W - inset*2
				if usable <= 8 {
					return
				}
				y := r.Y + r.H - 3
				p.Fill(ui.Rect{X: r.X + inset, Y: y, W: usable, H: 2}, t.Border.Alpha(.5), 1)
				remaining := alert.Deadline.Sub(a.Engine.Now())
				frac := clamp01(float64(remaining) / float64(core.PreRestAlertDuration))
				if frac > 0 {
					p.Fill(ui.Rect{X: r.X + inset, Y: y, W: usable * frac, H: 2}, t.Accent, 1)
					if !reduceMotion {
						p.AnimationFrameRate(30)
					}
				}
			})
		}
		row.Children(func() {
			iconBadge(c, alert.Icon, 36, 18, true)
			ui.Text(c, message).FontSize(13.5).FontWeight(500).LineHeight(1.3).Grow(1).MinWidth(0).MaxLines(2).Tooltip(message)
			if alert.Kind == "pre-rest" {
				pillButton(c, m.PostponeRest()).Disabled(!a.Engine.CanPostponeRest()).OnClick(func() {
					a.Engine.PostponeRest()
					a.requestSync()
				})
			}
			if alert.Kind == "reminder" && alert.RequiresConfirmation {
				id := alert.OccurrenceID
				pillButton(c, m.Snooze()).Label(m.SnoozeHelp()).OnClick(a.action(func() error { return a.Engine.SnoozeAlert(id) }))
				ui.PrimaryButton(c, m.Complete()).Radius(999).OnClick(a.action(func() error { return a.Engine.FinishAlert(id, "completed") }))
			} else {
				iconButton(c, "close-alert", "close", m.Close(), false).Size(32, 32).Radius(999).OnClick(a.action(a.Engine.DismissVisibleAlert))
			}
		})
	})
}
