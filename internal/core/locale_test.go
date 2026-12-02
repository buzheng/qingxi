package core

import (
	"testing"

	"qingxi-mygo/locales"
)

func TestDurationUsesLanguageCatalog(t *testing.T) {
	for _, test := range []struct {
		seconds        int
		language, want string
	}{
		{0, "en", "0 sec"}, {50, "zh-CN", "50 秒"}, {300, "en", "5 min"},
		{90, "zh-CN", "1 分 30 秒"}, {90, "en", "1 min 30 sec"},
	} {
		if got := FormatDuration(test.seconds, test.language); got != test.want {
			t.Errorf("%+v: got %q", test, got)
		}
	}
}

func TestValidationKeepsLocaleIndependentError(t *testing.T) {
	s := DefaultSettings()
	s.WorkMinutes = 1
	err := s.Validate()
	if err == nil {
		t.Fatal("invalid value accepted")
	}
	if got := locales.ErrorText("zh-CN", err); got != "工作间隔须为 5–180 分钟" {
		t.Fatal(got)
	}
	if got := locales.ErrorText("en", err); got != "Work interval must be 5–180 minutes" {
		t.Fatal(got)
	}
}
