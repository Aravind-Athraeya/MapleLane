// Package config is the one place that knows where a setting comes from.
//
// Before this package there were four copies of an `envOr` helper in four
// packages, and the only way to find out what the service could be told was
// to grep for os.Getenv. The settings are now declared in one list, with
// their defaults, their types and the reason each exists.
//
// # Files, then environment
//
// A base `config.yaml` holds what is true everywhere. An overlay named for
// the environment — `config.development.yaml`, `config.staging.yaml`,
// `config.production.yaml` — changes only the handful of keys that differ,
// so reading a staging file tells you what staging *is*, rather than
// re-stating the whole service. Environment variables override both.
//
// That order is deliberate. Files are for things a reviewer should see in a
// diff: which storage mode, which routing provider, how long a token lives.
// Environment is for the two kinds of value a file is wrong for — secrets,
// and whatever the host injects at deploy time.
//
// # Secrets are not in the files
//
// No password, signing secret or API key is ever read from YAML, and
// TestNoSecretsInConfigFiles fails the build if one appears. A config file
// is committed, copied into images, and pasted into issues. The split is
// not a convention to remember: secretKeys below is the list, and the test
// enforces it.
package config

import (
	"fmt"
	"strings"
	"time"

	"maplelane/pkg/auth"
	"maplelane/pkg/db"
	"maplelane/pkg/routing"
	"maplelane/pkg/storage"
)

// Environment names the overlay file to apply over the base config.
type Environment string

const (
	Development Environment = "development"
	Staging     Environment = "staging"
	Production  Environment = "production"
)

func (e Environment) Valid() bool {
	switch e {
	case Development, Staging, Production:
		return true
	}
	return false
}

// Config is everything the service can be told, resolved.
//
// The per-package Config types are reused rather than re-declared, so this
// package composes the service's settings without becoming a second
// definition of them.
type Config struct {
	Environment Environment
	Server      ServerConfig
	Database    db.Config
	Auth        AuthConfig
	Storage     storage.Config
	Routing     routing.Config
	Maps        MapsConfig
	Retention   RetentionConfig
}

type ServerConfig struct {
	Port string
	// ReadTimeout and WriteTimeout bound a slow client. Generous for
	// footage, which is a multi-megabyte upload from a moving car.
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type AuthConfig struct {
	Mode auth.Mode
	// Secret signs tokens. Environment only — never read from a file.
	Secret string
	// TokenTTL is how long a device token lasts.
	TokenTTL time.Duration
}

// MapsConfig is the one section the service does not consume itself.
//
// It is served to the apps, so which map a phone draws is a deployment
// decision rather than a release. This is the same argument as the scoring
// model: the client renders what the service decides, and a change here
// reaches both apps on a restart instead of through two app stores.
type MapsConfig struct {
	// Renderer is what draws the tiles on the phone: "apple" (MapKit, free,
	// iOS only), "osm" (OpenStreetMap tiles, free, both platforms),
	// "google" (billable per map load) or "schematic" (the Canvas/Shape
	// drawing that needs no vendor at all).
	Renderer string
	// AttributionRequired tells a client it must show the vendor's logo and
	// legal notice. True for Google and Apple; false for schematic.
	AttributionRequired bool
}

// RetentionConfig is how long footage lives. The domain holds the defaults;
// these exist so an operator can shorten them without a release.
type RetentionConfig struct {
	SweepInterval time.Duration
}

// Address is the listen address for net/http.
func (c Config) Address() string { return ":" + c.Server.Port }

// Validate refuses to start rather than starting wrong.
//
// Every check here is one where a silently-accepted mistake costs more than
// a failed boot: footage written to the wrong bucket, a production service
// with authentication off, a routing mode that will fail on the first real
// request rather than at startup.
func (c Config) Validate() error {
	if !c.Environment.Valid() {
		return fmt.Errorf(
			"unknown environment %q, expected development, staging or production",
			c.Environment)
	}
	if strings.TrimSpace(c.Server.Port) == "" {
		return fmt.Errorf("server.port is empty")
	}
	if !c.Auth.Mode.Valid() {
		return fmt.Errorf(
			"unknown auth.mode %q, expected off or required", c.Auth.Mode)
	}

	// Authentication off in production is the one combination worth
	// refusing outright. It is survivable in development and it is how the
	// apps are being built today, so it stays legal there.
	if c.Environment == Production && c.Auth.Mode == auth.ModeOff {
		return fmt.Errorf(
			"auth.mode=off is refused in production; set MAPLELANE_AUTH_MODE=required")
	}
	if c.Auth.Mode == auth.ModeRequired && strings.TrimSpace(c.Auth.Secret) == "" {
		return fmt.Errorf("auth.mode=required needs MAPLELANE_AUTH_SECRET")
	}

	switch c.Maps.Renderer {
	case "apple", "google", "osm", "schematic":
	default:
		return fmt.Errorf(
			"unknown maps.renderer %q, expected apple, google, osm or schematic",
			c.Maps.Renderer)
	}

	if err := validateStorage(c.Storage); err != nil {
		return err
	}
	return validateRouting(c.Routing)
}

func validateStorage(cfg storage.Config) error {
	switch cfg.Mode {
	case storage.ModeLocal:
		if strings.TrimSpace(cfg.LocalPath) == "" {
			return fmt.Errorf("storage.mode=local needs storage.local_path")
		}
	case storage.ModeS3:
		if strings.TrimSpace(cfg.S3Bucket) == "" {
			return fmt.Errorf("storage.mode=s3 needs MAPLELANE_S3_BUCKET")
		}
	default:
		return fmt.Errorf(
			"unknown storage.mode %q, expected local or s3", cfg.Mode)
	}
	return nil
}

func validateRouting(cfg routing.Config) error {
	switch cfg.Mode {
	case routing.ModeLocal, routing.ModeOSRM:
		return nil
	case routing.ModeGoogle:
		if strings.TrimSpace(cfg.APIKey) == "" {
			return fmt.Errorf(
				"routing.mode=google needs MAPLELANE_GOOGLE_MAPS_KEY")
		}
		return nil
	default:
		return fmt.Errorf(
			"unknown routing.mode %q, expected local, osrm or google", cfg.Mode)
	}
}
