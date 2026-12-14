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
	// AccountsRequired tells the apps to put sign-in in front of the product.
	//
	// Separate from Mode on purpose. Mode governs whether the service
	// *enforces* authentication; this governs whether the apps *ask* for it.
	// They are usually flipped together, but not always: a deployment can
	// want accounts enforced while a beta build still opens straight onto
	// the map, and the reverse — asking for a sign-in the service will not
	// honour — is a wall with nothing behind it.
	AccountsRequired bool
}

// MapsConfig is the one section the service does not consume itself.
//
// It is served to the apps, so which map a phone draws is a deployment
// decision rather than a release. This is the same argument as the scoring
// model: the client renders what the service decides, and a change here
// reaches both apps on a restart instead of through two app stores.
//
// Per platform, because the platforms do not have the same options. MapKit
// exists only on iOS and is free there; Google is the only vendor that
// looks identical on both. A single setting forced one compromise on both
// apps, which is the wrong shape for a decision that genuinely differs.
type MapsConfig struct {
	// IOSRenderer is "apple" (MapKit — free, keyless, iOS only), "google",
	// "osm" or "schematic".
	IOSRenderer string
	// AndroidRenderer is "google", "osm" or "schematic". Not "apple":
	// MapKit does not exist on Android.
	AndroidRenderer string
	// AttributionRequired tells a client it must show the vendor's logo and
	// legal notice. True for every vendor; false for schematic.
	AttributionRequired bool
	// AllowMixedVendors permits drawing one vendor's routes on another
	// vendor's map.
	//
	// Off by default and checked at startup. Google's terms restrict
	// displaying Google Maps content on a non-Google map, so pairing
	// routing.mode=google with an Apple or OpenStreetMap renderer is a
	// licensing question rather than a technical one. The service refuses
	// that combination rather than letting it ship by accident; setting
	// this says you have read the terms and decided, which is a decision
	// this code is not in a position to make for you.
	AllowMixedVendors bool
}

// RendererFor resolves the renderer a platform should use.
//
// An unknown platform gets the schematic drawing: it needs no vendor, no
// key and no network, so it is the only answer that is always correct.
func (m MapsConfig) RendererFor(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "ios":
		return m.IOSRenderer
	case "android":
		return m.AndroidRenderer
	default:
		return RendererSchematic
	}
}

// The renderers a client can be told to draw.
const (
	RendererApple     = "apple"
	RendererGoogle    = "google"
	RendererOSM       = "osm"
	RendererSchematic = "schematic"
)

// vendorTiles are the renderers that draw a third party's basemap.
//
// The schematic drawing is deliberately not here: it shows no vendor's
// tiles at all. Whether a route may be drawn on it is a question about the
// route's licence rather than about anyone else's map.
var vendorTiles = map[string]bool{
	RendererApple:  true,
	RendererGoogle: true,
	RendererOSM:    true,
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

	switch c.Maps.IOSRenderer {
	case RendererApple, RendererGoogle, RendererOSM, RendererSchematic:
	default:
		return fmt.Errorf(
			"unknown maps.ios_renderer %q, expected apple, google, osm or schematic",
			c.Maps.IOSRenderer)
	}
	switch c.Maps.AndroidRenderer {
	case RendererGoogle, RendererOSM, RendererSchematic:
	case RendererApple:
		return fmt.Errorf(
			"maps.android_renderer cannot be apple — MapKit does not exist on Android")
	default:
		return fmt.Errorf(
			"unknown maps.android_renderer %q, expected google, osm or schematic",
			c.Maps.AndroidRenderer)
	}

	if err := c.checkVendorMix(); err != nil {
		return err
	}

	if err := validateStorage(c.Storage); err != nil {
		return err
	}
	return validateRouting(c.Routing)
}

// checkVendorMix refuses to draw one vendor's routes on another's map.
//
// Google's terms restrict displaying Google Maps content — which includes
// a route from the Routes API — on a non-Google map. Pairing
// routing.mode=google with an Apple or OpenStreetMap renderer is therefore
// a licensing decision, and one made by whoever reads the terms, not by a
// default nobody revisits. The service refuses it unless told otherwise.
//
// The check runs the other way too: OpenStreetMap data is ODbL and may be
// drawn anywhere with attribution, so osrm routes on any map are fine and
// nothing here objects.
func (c Config) checkVendorMix() error {
	if c.Routing.Mode != routing.ModeGoogle || c.Maps.AllowMixedVendors {
		return nil
	}

	for _, pair := range []struct{ setting, renderer string }{
		{"maps.ios_renderer", c.Maps.IOSRenderer},
		{"maps.android_renderer", c.Maps.AndroidRenderer},
	} {
		if vendorTiles[pair.renderer] && pair.renderer != RendererGoogle {
			return fmt.Errorf(
				"routing.mode=google with %s=%s draws Google routes on a "+
					"non-Google map, which Google's terms restrict. Use "+
					"routing.mode=osrm for that platform's map, set %s=google, "+
					"or set maps.allow_mixed_vendors=true if you have read the "+
					"terms and decided otherwise",
				pair.setting, pair.renderer, pair.setting)
		}
	}
	return nil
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
