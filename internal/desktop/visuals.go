package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

func clamp01(v float64) float32 {
	return float32(min(1, max(0, v)))
}

const ringStart float32 = -math.Pi / 2

func arcPath(cx, cy, radius, sweepRad float32) *ui.Path {
	var p ui.Path
	steps := max(12, int(math.Ceil(float64(sweepRad)*48/math.Pi)))
	for i := 0; i <= steps; i++ {
		angle := float64(ringStart) + float64(sweepRad)*float64(i)/float64(steps)
		x := cx + radius*float32(math.Cos(angle))
		y := cy + radius*float32(math.Sin(angle))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p.Cap(ui.RoundCap).Join(ui.RoundJoin)
}

func ringGlow(p *ui.Painter, r ui.Rect, color ui.Color, radius, alpha, falloff, stop float32) {
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: .5, Y: .5}, Radius: radius, Oklab: true,
		Stops: []ui.GradientStop{
			{Color: color.Alpha(alpha), At: 0},
			{Color: color.Alpha(alpha * falloff), At: stop},
			{Color: ui.Transparent, At: 1},
		},
	}, r.W/2)
}

func countdownRing(c *ui.Context, progress float64, accent ui.Color, active bool, inner func()) {
	t := c.Theme()
	target := clamp01(progress)
	box := ui.Box(c.Key("home-countdown-ring")).Size(232, 232).Center()
	value := box.Animate("ring-progress", target, 220*time.Millisecond)

	glowAlpha := float32(.10)
	if t.Dark {
		glowAlpha = .16
	}
	if !active {
		glowAlpha = .05
	}

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		ringRadius := min(r.W, r.H)/2 - 12
		strokeWidth := float32(7)

		ringGlow(p, r, accent, ringRadius*1.04, glowAlpha, .45, .58)
		trackColor := t.Border.Alpha(.75)
		if t.Dark {
			trackColor = t.Border.Alpha(.9)
		}
		p.StrokePath(new(ui.Path).Circle(cx, cy, ringRadius), strokeWidth, trackColor)

		if active && value > 0.002 {
			sweep := value * 2 * math.Pi
			arc := arcPath(cx, cy, ringRadius, sweep)
			endColor := accent.Alpha(.88)
			if !t.Dark {
				endColor = t.AccentHover
			}
			p.StrokePathGradient(arc, strokeWidth, ui.LinearGradient{
				From:  accent,
				To:    endColor,
				Angle: 135,
				Oklab: true,
			})

			// Precision indicator dot at the tip of the arc.
			tipAngle := float64(ringStart + sweep)
			tx := cx + ringRadius*float32(math.Cos(tipAngle))
			ty := cy + ringRadius*float32(math.Sin(tipAngle))
			p.FillPath(new(ui.Path).Circle(tx, ty, strokeWidth*.52), accent)
			p.FillPath(new(ui.Path).Circle(tx, ty, strokeWidth*.22), cardSurface(t))
		}
	}).Children(func() {
		ui.Column(c).Width(178).Center().Gap(6).Children(inner)
	})
}

// restAtmosphereRing renders a localized breathing glow and thin progress halo
// centered on the break screen without tinting outer window corners.
func restAtmosphereRing(c *ui.Context, progress float64, theme *ui.Theme, inner func()) {
	target := clamp01(progress)
	box := ui.Box(c.Key("rest-atmosphere-ring")).Size(312, 312).Center()
	value := box.Animate("rest-ring", target, 240*time.Millisecond)

	breath := float32(0.5)
	if !c.Preferences().ReduceMotion {
		phase := box.Loop("rest-breath", 6*time.Second, ui.Linear)
		breath = 0.5 - 0.5*float32(math.Cos(float64(phase)*2*math.Pi))
	}

	baseGlow := float32(.11)
	if !theme.Dark {
		baseGlow = .09
	}

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		ringRadius := min(r.W, r.H)/2 - 18
		glowRadius := ringRadius * (0.94 + 0.10*breath)
		glowAlpha := baseGlow + 0.06*breath

		ringGlow(p, r, theme.Accent, glowRadius, glowAlpha, .4, .55)
		p.StrokePath(new(ui.Path).Circle(cx, cy, ringRadius), 3.5, theme.Text.Alpha(.14))

		if value > 0.002 {
			arc := arcPath(cx, cy, ringRadius, value*2*math.Pi)
			p.StrokePath(arc, 3.5, theme.Accent)
		}
	}).Children(func() {
		ui.Column(c).Width(240).Center().Gap(8).Children(inner)
	})
}

func dailyRestChart(c *ui.Context, days []core.DaySummary, locale string) {
	t := c.Theme()
	dense := len(days) > 7
	gap := float32(8)
	if dense {
		gap = 0
	}
	maxSeconds := int64(1)
	for _, d := range days {
		maxSeconds = max(maxSeconds, d.RestSeconds)
	}

	const chartHeight float32 = 128
	ui.Column(c.Key("daily-rest-chart")).FillWidth().Gap(10).Children(func() {
		// Bars layer with subtle horizontal reference lines.
		ui.Row(c).FillWidth().Height(chartHeight).Gap(gap).AlignItems(ui.Stretch).Draw(func(p *ui.Painter, r ui.Rect) {
			lineColor := t.Border.Alpha(.55)
			for _, frac := range []float32{0.0, 0.5, 1.0} {
				y := r.Y + 6 + (r.H-10)*frac
				p.Line(r.X, y, r.X+r.W, y, 1, lineColor)
			}
		}).Children(func() {
			for i, d := range days {
				isToday := i == len(days)-1
				ratio := float32(d.RestSeconds) / float32(maxSeconds)
				durText := core.FormatDuration(int(d.RestSeconds), locale)
				tip := fmt.Sprintf("%s · %s", d.Date, durText)

				col := ui.Column(c.Key("bar-" + d.Date)).Grow(1).MinWidth(0).FillHeight().
					AlignItems(ui.Center).Tooltip(tip).Label(tip)
				hovered := col.Hovered()
				animRatio := col.Animate("h", ratio, 220*time.Millisecond)
				col.Draw(func(p *ui.Painter, r ui.Rect) {
					barW := min(float32(30), max(float32(14), r.W*.56))
					if dense {
						barW = r.W * .68
					}
					x := r.X + (r.W-barW)/2
					bottom := r.Y + r.H - 4
					usable := r.H - 12

					if d.RestSeconds <= 0 {
						p.Fill(ui.Rect{X: x, Y: bottom - 4, W: barW, H: 4}, t.Border.Alpha(.75), 2)
						return
					}
					barH := max(float32(8), usable*animRatio)
					barRect := ui.Rect{X: x, Y: bottom - barH, W: barW, H: barH}
					fill := t.Accent.Alpha(.48)
					if isToday {
						fill = t.Accent
					}
					if hovered {
						fill = t.AccentHover
					}
					p.Fill(barRect, fill, 6)
				})
			}
		})

		if dense {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
				const ticks = 6
				for i := range ticks {
					day := days[int(math.Round(float64(i*(len(days)-1))/(ticks-1)))]
					label := ui.Text(c, day.Date[5:]).FontSize(11).FontFeatures("tnum").TextColor(t.TextMuted)
					if i == ticks-1 {
						label.FontWeight(600).TextColor(t.Text)
					}
				}
			})
			return
		}

		// Date labels and compact duration captions.
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			for i, d := range days {
				isToday := i == len(days)-1
				shortDate := d.Date[5:]
				labelColor := t.TextMuted
				if isToday {
					labelColor = t.Text
				}
				ui.Column(c.Key("label-" + d.Date)).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(2).Children(func() {
					txt := ui.Text(c, shortDate).FontSize(11).FontFeatures("tnum").TextColor(labelColor).MaxLines(1)
					if isToday {
						txt.FontWeight(600)
					}
					if d.RestSeconds > 0 {
						ui.Text(c, core.FormatDuration(int(d.RestSeconds), locale)).FontSize(10).FontFeatures("tnum").TextColor(t.TextMuted).MaxLines(1)
					} else {
						ui.Text(c, "—").FontSize(10).TextColor(t.TextMuted.Alpha(.6)).MaxLines(1)
					}
				})
			}
		})
	})
}
