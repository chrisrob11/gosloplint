// Package config stands in for the AWS SDK's config package.
package config

// Config is a loaded AWS configuration.
type Config struct{ Region string }

// Load loads the configuration.
func Load() (Config, error) { return Config{}, nil }
