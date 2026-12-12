package core

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"qingxi-mygo/locales"
)

const StatusOutsideSchedule = "outside-schedule"
const alwaysActive = "always"

const dayMinutes = 24 * 60
const weekMinutes = 7 * dayMinutes

type TimeRange struct {
	StartMinute int `json:"startMinute"`
	EndMinute   int `json:"endMinute"`
}

type ActiveSchedule struct {
	Enabled  bool    `json:"enabled"`
	Weekdays [7]bool `json:"weekdays"` // Monday through Sunday.
	// The first period retains the original settings file format.
	StartMinute       int         `json:"startMinute"`
	EndMinute         int         `json:"endMinute"`
	AdditionalPeriods []TimeRange `json:"additionalPeriods,omitempty"`
}

func (s ActiveSchedule) Periods() []TimeRange {
	return append([]TimeRange{{s.StartMinute, s.EndMinute}}, s.AdditionalPeriods...)
}

// NextPeriod suggests two hours, preferring a one-hour gap after the last row.
// Equal endpoints leave an unsaved draft when there is no room.
func (s ActiveSchedule) NextPeriod() TimeRange {
	periods := s.Periods()
	start := (periods[len(periods)-1].EndMinute + 60) % dayMinutes
	s.AdditionalPeriods = append(slices.Clone(s.AdditionalPeriods), TimeRange{})
	for i := -1; i < len(periods); i++ {
		if i >= 0 {
			start = periods[i].EndMinute
		}
		p := TimeRange{start, (start + 120) % dayMinutes}
		s.AdditionalPeriods[len(s.AdditionalPeriods)-1] = p
		if s.Validate() == nil {
			return p
		}
	}
	return TimeRange{start, start}
}

func (s ActiveSchedule) Validate() error {
	_, err := s.compile()
	return err
}

type workWeek []TimeRange

// Expand local wall-clock times once per settings change, including Sunday
// night. Touching periods form one continuous window even across midnight.
func (s ActiveSchedule) compile() (workWeek, error) {
	if s.Weekdays == [7]bool{} {
		return nil, locales.Error("validationScheduleDays")
	}
	periods := s.Periods()
	for _, p := range periods {
		if p.StartMinute < 0 || p.StartMinute >= dayMinutes || p.EndMinute < 0 || p.EndMinute >= dayMinutes {
			return nil, locales.Error("validationScheduleTime")
		}
		if p.StartMinute == p.EndMinute {
			return nil, locales.Error("validationScheduleDifferentTimes")
		}
	}
	spans := make([]TimeRange, 0, 7*len(periods)+1)
	for day, on := range s.Weekdays {
		if !on {
			continue
		}
		for _, p := range periods {
			start, end := day*dayMinutes+p.StartMinute, day*dayMinutes+p.EndMinute
			if end < start {
				end += dayMinutes
			}
			spans = append(spans, TimeRange{start, end})
			if end >= weekMinutes {
				spans = append(spans, TimeRange{start - weekMinutes, end - weekMinutes})
			}
		}
	}
	slices.SortFunc(spans, func(a, b TimeRange) int { return cmp.Compare(a.StartMinute, b.StartMinute) })
	merged := spans[:0]
	for _, span := range spans {
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if span.StartMinute < last.EndMinute {
				return nil, locales.Error("validationScheduleOverlap")
			}
			if span.StartMinute == last.EndMinute {
				last.EndMinute = span.EndMinute
				continue
			}
		}
		merged = append(merged, span)
	}
	// Monday's first period may continue a chain that started before Sunday.
	if len(merged) > 1 && merged[0].StartMinute < 0 {
		merged[0].StartMinute = merged[len(merged)-1].StartMinute - weekMinutes
	}
	if !s.Enabled {
		return nil, nil
	}
	return merged, nil
}

func (w workWeek) window(now time.Time) string {
	if len(w) == 0 {
		return alwaysActive
	}

	day := (int(now.Weekday()) + 6) % 7
	minute := day*dayMinutes + now.Hour()*60 + now.Minute()
	for _, span := range w {
		if minute < span.StartMinute || minute >= span.EndMinute {
			continue
		}
		if span.EndMinute-span.StartMinute >= weekMinutes {
			return alwaysActive
		}
		// A negative start belongs to the preceding week.
		start := span.StartMinute + weekMinutes
		return date(now.AddDate(0, 0, start/dayMinutes-7-day)) + ":" + strconv.Itoa(start%dayMinutes)
	}
	return ""
}

func (e *Engine) inCurrentSchedule(now time.Time, target int64) bool {
	window := e.week.window(now)
	return window != "" && window == e.week.window(time.Unix(target, 0).In(now.Location()))
}

func (e *Engine) syncSchedule(now time.Time) error {
	window := e.week.window(now)
	previous := e.scheduleWindow
	if window != previous {
		e.scheduleWindow = window
		if window == "" || (previous != "" && previous != alwaysActive && window != alwaysActive) {
			e.Alert = nil
			clear(e.elapsed)
			switch {
			case e.State.Status == "working" || e.State.Status == StatusIdle:
				e.State = State{Status: StatusOutsideSchedule}
			case e.State.Status == "paused" && !e.HasRest():
				e.State.setPausedRound(StatusOutsideSchedule, int64(e.Settings.WorkMinutes*60))
			}
			e.scheduleResetPending = true
		}
	}
	if e.scheduleResetPending {
		for _, id := range e.active {
			if err := e.FinishAlert(id, "expired"); err != nil {
				return err
			}
		}
		e.scheduleResetPending = false
	}
	return nil
}
