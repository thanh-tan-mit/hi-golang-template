// Package config loads typed settings from environment variables.
//
// Declare a struct with `env` tags, call Load once at startup and pass values
// down explicitly. Nothing else in a service should read the environment.
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Validator is implemented by settings that have cross field rules.
type Validator interface {
	Validate() error
}

// Load parses the process environment into T and validates it.
func Load[T any]() (T, error) {
	return load[T](env.Options{})
}

// LoadFrom parses values from vars instead of the process environment.
func LoadFrom[T any](vars map[string]string) (T, error) {
	return load[T](env.Options{Environment: vars})
}

func load[T any](opts env.Options) (T, error) {
	var settings T
	if err := env.ParseWithOptions(&settings, opts); err != nil {
		return settings, fmt.Errorf("parse environment: %w", err)
	}
	if v, ok := any(&settings).(Validator); ok {
		if err := v.Validate(); err != nil {
			return settings, fmt.Errorf("validate config: %w", err)
		}
	}
	return settings, nil
}
