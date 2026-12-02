package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// Store is confined to the owning engine goroutine. Writes retain the previous
// valid document and restore it if replacing the primary file fails.
type Store struct{ Dir string }

func (s Store) Write(name string, v any) error {
	p := filepath.Join(s.Dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".qingxi-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if _, err = os.Stat(p); err == nil {
		if err = os.Remove(p + ".bak"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err = os.Rename(p, p+".bak"); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err = os.Rename(tmp, p); err != nil {
		if _, statErr := os.Stat(p + ".bak"); statErr == nil {
			_ = os.Rename(p+".bak", p)
		}
		return err
	}
	return nil
}
func (s Store) Read(name string, v any, validate func() error) (bool, error) {
	p := filepath.Join(s.Dir, name)
	for _, candidate := range []string{p, p + ".bak"} {
		b, err := os.ReadFile(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		target := reflect.ValueOf(v).Elem()
		target.Set(reflect.Zero(target.Type()))
		err = json.Unmarshal(b, v)
		if err == nil && validate != nil {
			err = validate()
		}
		if errors.Is(err, ErrUnsupportedSchema) {
			return false, err
		}
		if err != nil {
			invalid := candidate + fmt.Sprintf(".%d.invalid.bak", time.Now().UnixNano())
			if moveErr := os.Rename(candidate, invalid); moveErr != nil {
				return false, moveErr
			}
			continue
		}
		if candidate != p {
			if err = os.WriteFile(p, b, 0600); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil
}
func (s Store) Days(folder string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, folder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, e := range entries {
		n := strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".bak"), ".json")
		if len(n) != 10 {
			continue
		}
		if _, err := time.Parse("2006-01-02", n); err == nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}
func loadSettings(s Store) (Settings, error) {
	result := DefaultSettings()
	raw := map[string]json.RawMessage{}
	found, err := s.Read("settings.json", &raw, func() error {
		candidate := DefaultSettings()
		b, _ := json.Marshal(raw)
		if e := json.Unmarshal(b, &candidate); e != nil {
			return e
		}
		return candidate.Validate()
	})
	if err != nil {
		return result, err
	}
	if found {
		b, _ := json.Marshal(raw)
		err = json.Unmarshal(b, &result)
	}
	return result, err
}
