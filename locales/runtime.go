package locales

import (
	"maps"

	"github.com/egoist/mygo/i18n"
)

// Match resolves a preference list with the same matcher as MyGo's controls.
func Match(preferred []string) string {
	supported := Catalog.Languages()
	if len(preferred) == 1 {
		for _, tag := range supported {
			if tag == preferred[0] {
				return tag
			}
		}
	}
	if tag := i18n.Match(preferred, supported); tag != "" {
		return tag
	}
	return Catalog.Source()
}

func Supports(tag string) bool {
	for _, supported := range Catalog.Languages() {
		if tag == supported {
			return true
		}
	}
	return false
}

// messageError keeps the message key until presentation, so an error follows
// a later language change without making core logic depend on the UI locale.
type messageError struct {
	key   string
	args  map[string]any
	cause error
}

func Error(key string, args ...map[string]any) error {
	return WrapError(nil, key, args...)
}

func WrapError(cause error, key string, args ...map[string]any) error {
	var values map[string]any
	if len(args) > 0 {
		values = maps.Clone(args[0])
	}
	return &messageError{key: key, args: values, cause: cause}
}

func (e *messageError) Error() string { return e.format(Catalog.Source()) }
func (e *messageError) Unwrap() error { return e.cause }

func (e *messageError) format(language string) string {
	args := maps.Clone(e.args)
	if e.cause != nil {
		if args == nil {
			args = map[string]any{}
		}
		args["detail"] = ErrorText(language, e.cause)
	}
	return Catalog.Format(language, e.key, args)
}

// ErrorText translates application errors and retains native/system diagnostic
// text for errors originating outside the application's catalogs.
func ErrorText(language string, err error) string {
	if err == nil {
		return ""
	}
	if message, ok := err.(*messageError); ok {
		return message.format(language)
	}
	return err.Error()
}
