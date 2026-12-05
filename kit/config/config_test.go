package config

import (
	"errors"
	"testing"
	"time"
)

type sample struct {
	DSN     string        `env:"DSN,required,notEmpty"`
	Timeout time.Duration `env:"TIMEOUT" envDefault:"3s"`
}

func (s *sample) Validate() error {
	if s.Timeout <= 0 {
		return errors.New("TIMEOUT must be positive")
	}
	return nil
}

func TestLoadAppliesDefaults(t *testing.T) {
	got, err := LoadFrom[sample](map[string]string{"DSN": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Timeout != 3*time.Second {
		t.Fatalf("timeout = %s", got.Timeout)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	cases := map[string]map[string]string{
		"missing required": {},
		"empty required":   {"DSN": ""},
		"failed validate":  {"DSN": "x", "TIMEOUT": "-1s"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadFrom[sample](vars); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
