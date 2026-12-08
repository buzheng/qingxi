package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"qingxi-mygo/internal/core"
)

func clamp01(v float64) float32 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return float32(v)
}

func arcPath(cx, cy, radius, startRad, sweepRad float32) *ui.Path {
	var p ui.Path
	steps := max(12, int(math.Ceil(math.Abs(float64(sweepRad))*48/math.Pi)))
	for i := 0; i <= steps; i++ {
		angle := float64(startRad) + float64(sweepRad)*float64(i)/float64(steps)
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

// countdownRing renders the circular hero progress meter for the home view.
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

		// Soft localized radial aura behind the ring.
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .5, Y: .5},
			Radius: ringRadius * 1.04,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(glowAlpha), At: 0},
				{Color: accent.Alpha(glowAlpha * .45), At: .58},
				{Color: ui.Transparent, At: 1},
			},
		}, r.W/2)

		// Track ring.
		var track ui.Path
		track.Circle(cx, cy, ringRadius)
		trackColor := t.Border.Alpha(.75)
		if t.Dark {
			trackColor = t.Border.Alpha(.9)
		}
		p.StrokePath(&track, strokeWidth, trackColor)

		if active && value > 0.002 {
			sweep := value * 2 * math.Pi
			start := float32(-math.Pi / 2)
			arc := arcPath(cx, cy, ringRadius, start, sweep)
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
			tipAngle := float64(start + sweep)
			tx := cx + ringRadius*float32(math.Cos(tipAngle))
			ty := cy + ringRadius*float32(math.Sin(tipAngle))
			var dot ui.Path
			dot.Circle(tx, ty, strokeWidth*.52)
			p.FillPath(&dot, accent)
			var innerDot ui.Path
			innerDot.Circle(tx, ty, strokeWidth*.22)
			p.FillPath(&innerDot, cardSurface(t))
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

	lightBg := colorLuminance(theme.Background) > 0.179
	glowColor := theme.Accent
	baseGlow := float32(.11)
	if lightBg {
		baseGlow = .09
	}

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		ringRadius := min(r.W, r.H)/2 - 18
		glowRadius := ringRadius * (0.94 + 0.10*breath)
		glowAlpha := baseGlow + 0.06*breath

		// Strictly fades to transparent inside the box bounds so outer pixels stay exact.
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .5, Y: .5},
			Radius: glowRadius,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: glowColor.Alpha(glowAlpha), At: 0},
				{Color: glowColor.Alpha(glowAlpha * .4), At: .55},
				{Color: ui.Transparent, At: 1},
			},
		}, r.W/2)

		var track ui.Path
		track.Circle(cx, cy, ringRadius)
		p.StrokePath(&track, 3.5, theme.Text.Alpha(.14))

		if value > 0.002 {
			arc := arcPath(cx, cy, ringRadius, float32(-math.Pi/2), value*2*math.Pi)
			p.StrokePath(arc, 3.5, theme.Accent)
		}
	}).Children(func() {
		ui.Column(c).Width(240).Center().Gap(8).Children(inner)
	})
}

// dailyRestChart draws a 7-day rounded vertical bar chart with hover states and tooltips.
func dailyRestChart(c *ui.Context, days []core.DaySummary, locale string) {
	if len(days) == 0 {
		return
	}
	t := c.Theme()
	maxSeconds := int64(1)
	for _, d := range days {
		maxSeconds = max(maxSeconds, d.RestSeconds)
	}

	const chartHeight float32 = 128
	ui.Column(c.Key("daily-rest-chart")).FillWidth().Gap(10).Children(func() {
		// Bars layer with subtle horizontal reference lines.
		ui.Row(c).FillWidth().Height(chartHeight).Gap(8).AlignItems(ui.Stretch).Draw(func(p *ui.Painter, r ui.Rect) {
			lineColor := t.Border.Alpha(.55)
			for _, frac := range []float32{0.0, 0.5, 1.0} {
				y := r.Y + 6 + (r.H-10)*frac
				p.Line(r.X, y, r.X+r.W, y, 1, lineColor)
			}
		}).Children(func() {
			for i, day := range days {
				d := day
				isToday := i == len(days)-1
				ratio := float32(d.RestSeconds) / float32(maxSeconds)
				durText := core.FormatDuration(int(d.RestSeconds), locale)
				tip := fmt.Sprintf("%s · %s", d.Date, durText)

				col := ui.Column(c.Key("bar-"+d.Date)).Grow(1).MinWidth(0).FillHeight().
					AlignItems(ui.Center).Tooltip(tip).Label(tip)
				hovered := col.Hovered()
				animRatio := col.Animate("h", ratio, 220*time.Millisecond)
				col.Draw(func(p *ui.Painter, r ui.Rect) {
					barW := min(float32(30), max(float32(14), r.W*.56))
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

		// Date labels and compact duration captions.
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			for i, day := range days {
				d := day
				isToday := i == len(days)-1
				shortDate := d.Date
				if len(shortDate) >= 5 {
					shortDate = shortDate[5:]
				}
				labelColor := t.TextMuted
				if isToday {
					labelColor = t.Text
				}
				ui.Column(c.Key("label-"+d.Date)).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(2).Children(func() {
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
