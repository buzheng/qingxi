package locales

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func catalogMessages(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	b, err := files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]json.RawMessage
	if err = json.Unmarshal(b, &values); err != nil {
		t.Fatal(err)
	}
	for key := range values {
		if strings.HasPrefix(key, "@") {
			delete(values, key)
		}
	}
	return values
}

func TestCatalogKeyParity(t *testing.T) {
	source := catalogMessages(t, "en.json")
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		translated := catalogMessages(t, name)
		for key := range source {
			if _, ok := translated[key]; !ok {
				t.Errorf("%s missing %s", name, key)
			}
		}
		for key, value := range translated {
			if _, ok := source[key]; !ok {
				t.Errorf("%s unknown key %s", name, key)
			}
			var message string
			if err := json.Unmarshal(value, &message); err != nil || message == "" {
				t.Errorf("%s invalid/empty message %s", name, key)
			}
		}
	}
}

func TestLocaleMatchingAndMessages(t *testing.T) {
	for _, test := range []struct {
		preferred []string
		want      string
	}{
		{[]string{"zh-Hans-CN"}, "zh-CN"}, {[]string{"en-GB"}, "en"},
		{[]string{"fr-FR", "zh-CN"}, "zh-CN"}, {[]string{"fr-FR"}, "en"}, {nil, "en"},
	} {
		if got := Match(test.preferred); got != test.want {
			t.Errorf("Match(%v)=%q want %q", test.preferred, got, test.want)
		}
	}
	if In("zh-CN").AppName() != "轻息" || In("en").AppName() != "QingXi" {
		t.Fatal("app names changed")
	}
	if In("fr-FR").Save() != "Save" {
		t.Fatal("missing language did not fall back to source")
	}
	if got := In("zh-CN").HomePlan("50 分钟", "5 分钟"); got != "每 50 分钟，休息 5 分钟" {
		t.Fatal(got)
	}
	if got := In("en").PreRestNotice(30, "5 min"); got != "Break in 30 seconds · 5 min" {
		t.Fatal(got)
	}
	if got := In("zh-CN").ReminderEditLabel("喝水"); got != "编辑 喝水" {
		t.Fatal(got)
	}
}

func TestErrorTranslationAndWrapping(t *testing.T) {
	sentinel := Error("errorUnsupportedSchema")
	err := WrapError(sentinel, "errorUnsupportedReminderSchema", map[string]any{"version": 2})
	if !errors.Is(err, sentinel) {
		t.Fatal("lost error identity")
	}
	if got := ErrorText("zh-CN", err); got != "不支持的提醒配置版本：2" {
		t.Fatal(got)
	}
	if got := ErrorText("en", err); got != "Unsupported reminder schema: 2" {
		t.Fatal(got)
	}
	native := errors.New("native disk error")
	if ErrorText("zh-CN", native) != native.Error() {
		t.Fatal("changed native diagnostic")
	}
}

// Message keys carried by errors are runtime identifiers rather than generated
// function calls. Validate their references against the shipped resources.
func TestApplicationErrorKeysExist(t *testing.T) {
	messages := catalogMessages(t, "en.json")
	for _, folder := range []string{"core", "desktop"} {
		paths, err := filepath.Glob(filepath.Join("..", "internal", folder, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := selector.X.(*ast.Ident)
				if !ok || pkg.Name != "locales" {
					return true
				}
				index := 0
				switch selector.Sel.Name {
				case "Error":
				case "WrapError":
					index = 1
				default:
					return true
				}
				if len(call.Args) <= index {
					t.Errorf("%s: missing error key", path)
					return true
				}
				literal, ok := call.Args[index].(*ast.BasicLit)
				if !ok {
					return true
				}
				key, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Error(err)
					return true
				}
				if _, ok := messages[key]; !ok {
					t.Errorf("%s: unknown error message key %s", path, key)
				}
				return true
			})
		}
	}
}
