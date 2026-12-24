package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"qingxi-mygo/locales"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrUnsupportedSchema = locales.Error("errorUnsupportedSchema")

type Settings struct {
	WorkMinutes         int            `json:"workMinutes"`
	RestSeconds         int            `json:"restSeconds"`
	SmartPauseEnabled   bool           `json:"smartPauseEnabled"`
	ActiveSchedule      ActiveSchedule `json:"activeSchedule"`
	RestBackgroundColor string         `json:"restBackgroundColor"`
	RestMessages        string         `json:"restMessages"`
	RestPolicy          string         `json:"restPolicy"`
	SoundEnabled        bool           `json:"soundEnabled"`
	ShowTrayCountdown   bool           `json:"showTrayCountdown"`
	AutoCheckUpdates    bool           `json:"autoCheckUpdates"`
	AutoStart           bool           `json:"autoStart"`
	Language            string         `json:"language"`
	Theme               string         `json:"theme"`
	TransparencyEnabled bool           `json:"transparencyEnabled"`
}

const DefaultRestBackgroundColor = "#000000"

var Themes = []string{"system", "light", "dark"}

func DefaultSettings() Settings {
	return Settings{
		WorkMinutes: 50, RestSeconds: 300, Theme: "system", TransparencyEnabled: true,
		ActiveSchedule:   ActiveSchedule{Weekdays: [7]bool{true, true, true, true, true}, StartMinute: 9 * 60, EndMinute: 18 * 60},
		AutoCheckUpdates: true, RestBackgroundColor: DefaultRestBackgroundColor, RestPolicy: "skippable", SoundEnabled: true, ShowTrayCountdown: true, Language: "system",
	}
}
func (s *Settings) SetStrict(on bool) {
	s.RestPolicy = "skippable"
	if on {
		s.RestPolicy = "forced"
	}
}
func (s Settings) Validate() error {
	_, err := s.validatedWeek()
	return err
}
func (s Settings) validatedWeek() (workWeek, error) {
	if s.WorkMinutes < 5 || s.WorkMinutes > 180 {
		return nil, locales.Error("validationWorkInterval")
	}
	if !slices.Contains(restDurations, s.RestSeconds) {
		return nil, locales.Error("validationRestDuration")
	}
	if s.RestPolicy != "skippable" && s.RestPolicy != "forced" {
		return nil, locales.Error("validationRestPolicy")
	}
	if len(s.RestBackgroundColor) != 7 || s.RestBackgroundColor[0] != '#' {
		return nil, locales.Error("validationRestBackgroundColor")
	}
	if _, err := hex.DecodeString(s.RestBackgroundColor[1:]); err != nil {
		return nil, locales.Error("validationRestBackgroundColor")
	}
	if s.Language != "system" && !locales.Supports(s.Language) {
		return nil, locales.Error("validationLanguage")
	}
	if !slices.Contains(Themes, s.Theme) {
		return nil, locales.Error("validationTheme")
	}
	return s.ActiveSchedule.compile()
}

var restDurations = func() []int {
	r := []int{10, 20, 30, 40, 50}
	for n := 60; n <= 3600; n += 60 {
		r = append(r, n)
	}
	return r
}()

func RestDurations() []int { return slices.Clone(restDurations) }

type State struct {
	Status               string  `json:"status"`
	PreviousStatus       *string `json:"previousStatus"`
	RoundStartAt         *int64  `json:"roundStartAt"`
	RoundEndAt           *int64  `json:"roundEndAt"`
	RemainingSeconds     int64   `json:"remainingSeconds"`
	PreRestReminderShown bool    `json:"preRestReminderShown"`
	PauseUntil           *int64  `json:"pauseUntil"`
}
type Reminder struct {
	ID                   string  `json:"id"`
	PresetKind           *string `json:"presetKind"`
	IconKey              string  `json:"iconKey"`
	IconCustomized       bool    `json:"iconCustomized,omitempty"`
	Title                string  `json:"title"`
	Content              string  `json:"content"`
	IntervalMinutes      int     `json:"intervalMinutes"`
	RequiresConfirmation bool    `json:"requiresConfirmation"`
	Enabled              bool    `json:"enabled"`
	CreatedAt            int64   `json:"createdAt"`
	UpdatedAt            int64   `json:"updatedAt"`
	DeletedAt            *int64  `json:"deletedAt"`
}

var IconKeys = []string{"bell", "monitorOff", "personStanding", "accessibility", "footprints", "mountain", "wind", "heartPulse", "hand", "pill", "apple", "moon", "blink", "water"}

// DisplayIcon preserves preset icons from files written before icon customization.
func (r Reminder) DisplayIcon() string {
	if r.PresetKind != nil && !r.IconCustomized {
		return *r.PresetKind
	}
	return r.IconKey
}

func (r Reminder) Validate() error {
	n := utf8.RuneCountInString(strings.TrimSpace(r.Title))
	if n < 1 || n > 40 {
		return locales.Error("validationReminderTitle")
	}
	if utf8.RuneCountInString(r.Content) > 160 {
		return locales.Error("validationReminderContent")
	}
	if r.IntervalMinutes < 1 || r.IntervalMinutes > 240 {
		return locales.Error("validationReminderInterval")
	}
	if !slices.Contains(IconKeys, r.IconKey) {
		return locales.Error("validationIcon")
	}
	if r.PresetKind != nil && *r.PresetKind != "blink" && *r.PresetKind != "water" {
		return locales.Error("validationPreset")
	}
	return nil
}

type Occurrence struct {
	ID                   string `json:"id"`
	ReminderID           string `json:"reminderId"`
	ReminderTitle        string `json:"reminderTitle"`
	RequiresConfirmation bool   `json:"requiresConfirmation"`
	ScheduledAt          int64  `json:"scheduledAt"`
	FirstShownAt         *int64 `json:"firstShownAt"`
	CompletedAt          *int64 `json:"completedAt"`
	EndedAt              *int64 `json:"endedAt"`
	Status               string `json:"status"`
	DeliveryCount        int    `json:"deliveryCount"`
}

func (o Occurrence) Terminal() bool {
	return o.Status == "completed" || o.Status == "dismissed" || o.Status == "expired"
}

type RestSession struct {
	ID             string `json:"id"`
	Source         string `json:"source"`
	PlannedSeconds int    `json:"plannedSeconds"`
	StartedAt      int64  `json:"startedAt"`
	EndedAt        *int64 `json:"endedAt"`
	ActiveSeconds  int64  `json:"activeSeconds"`
	Outcome        string `json:"outcome"`
}
type ReminderDocument struct {
	SchemaVersion int        `json:"schemaVersion"`
	Reminders     []Reminder `json:"reminders"`
}
type ReminderDay struct {
	SchemaVersion int          `json:"schemaVersion"`
	Date          string       `json:"date"`
	Occurrences   []Occurrence `json:"occurrences"`
}
type RestDay struct {
	SchemaVersion int           `json:"schemaVersion"`
	Date          string        `json:"date"`
	Sessions      []RestSession `json:"sessions"`
}
type DaySummary struct {
	Date                                                       string
	TotalCount, CompletedCount, SkippedCount, InterruptedCount int
	RestSeconds                                                int64
}
type ReminderSummary struct {
	ReminderID, ReminderTitle                                   string
	ReminderCount, ConfirmationRequiredCount, ConfirmationCount int
	CompletionRate                                              *float64
}
type Summary struct {
	Days                                                        []DaySummary
	TotalCount, CompletedCount, SkippedCount, InterruptedCount  int
	RestSeconds                                                 int64
	ScheduledCount, ManualCount                                 int
	ReminderCount, ConfirmationRequiredCount, ConfirmationCount int
	CompletionRate                                              *float64
	ByReminder                                                  []ReminderSummary
}

const PreRestAlertDuration = 5 * time.Second

type Alert struct {
	Kind, OccurrenceID, Message, Icon string
	RequiresConfirmation              bool
	Deadline                          time.Time
}

func ptr[T any](v T) *T { return &v }
func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func date(t time.Time) string { return t.Format("2006-01-02") }
func ratio(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	return ptr(float64(n) / float64(d))
}
