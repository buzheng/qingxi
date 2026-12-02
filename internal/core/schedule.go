package core

import (
	"qingxi-mygo/locales"
	"time"
)

const StatusOutsideSchedule = "outside-schedule"
const alwaysActive = "always"

type ActiveSchedule struct {
	Enabled     bool    `json:"enabled"`
	Weekdays    [7]bool `json:"weekdays"` // Monday through Sunday.
	StartMinute int     `json:"startMinute"`
	EndMinute   int     `json:"endMinute"`
}

func (s ActiveSchedule) Validate() error {
	if s.Weekdays == [7]bool{} {
		return locales.Error("validationScheduleDays")
	}
	if s.StartMinute < 0 || s.StartMinute >= 24*60 || s.EndMinute < 0 || s.EndMinute >= 24*60 {
		return locales.Error("validationScheduleTime")
	}
	if s.StartMinute == s.EndMinute {
		return locales.Error("validationScheduleDifferentTimes")
	}
	return nil
}

// window identifies an active period by its local start date.
func (s ActiveSchedule) window(now time.Time) string {
	if !s.Enabled {
		return alwaysActive
	}
	minute := now.Hour()*60 + now.Minute()
	if s.StartMinute < s.EndMinute {
		if minute < s.StartMinute || minute >= s.EndMinute {
			return ""
		}
	} else if minute < s.StartMinute {
		if minute >= s.EndMinute {
			return ""
		}
		now = now.AddDate(0, 0, -1)
	}
	if !s.Weekdays[(int(now.Weekday())+6)%7] {
		return ""
	}
	return date(now)
}

func (e *Engine) inCurrentSchedule(now time.Time, target int64) bool {
	schedule := e.Settings.ActiveSchedule
	window := schedule.window(now)
	return window != "" && window == schedule.window(time.Unix(target, 0).In(now.Location()))
}

func (e *Engine) syncSchedule(now time.Time) error {
	window := e.Settings.ActiveSchedule.window(now)
	previous := e.scheduleWindow
	if window != previous {
		e.scheduleWindow = window
		if window == "" || (previous != "" && previous != alwaysActive && window != alwaysActive) {
			e.Alert = nil
			clear(e.elapsed)
			switch {
			case e.State.Status == "working":
				e.State = State{Status: StatusOutsideSchedule}
			case e.State.Status == "paused" && !e.HasRest():
				e.State.PreviousStatus = ptr(StatusOutsideSchedule)
				e.State.RemainingSeconds = int64(e.Settings.WorkMinutes * 60)
				e.State.PreRestReminderShown = false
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
