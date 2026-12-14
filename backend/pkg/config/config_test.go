package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"maplelane/pkg/auth"
	"maplelane/pkg/routing"
	"maplelane/pkg/storage"
)

// configDir is the real config/ directory, so these tests assert on the
// files that actually ship rather than on fixtures that could drift from
// them.
func configDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "config"))
	if err != nil {
		t.Fatalf("resolve config dir: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("config dir missing: %v", err)
	}
	return dir
}

// clearEnv removes every MAPLELANE_ variable for the duration of a test.
//
// Without this the suite would pass or fail depending on the shell it was
// run from, which is the opposite of what a config test is for.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, EnvPrefix+"_") {
			t.Setenv(key, "")
			os.Unsetenv(key)
		}
	}
}

func TestDevelopmentNeedsNothing(t *testing.T) {
	clearEnv(t)

	cfg, err := Load(configDir(t))
	if err != nil {
		t.Fatalf("a clean checkout must start with no environment set: %v", err)
	}

	if cfg.Environment != Development {
		t.Errorf("environment = %q, want development", cfg.Environment)
	}
	if cfg.Storage.Mode != storage.ModeLocal {
		t.Errorf("storage.mode = %q, want local — development must cost nothing",
			cfg.Storage.Mode)
	}
	if cfg.Routing.Mode != routing.ModeLocal {
		t.Errorf("routing.mode = %q, want local — development must need no key",
			cfg.Routing.Mode)
	}
	if cfg.Auth.Mode != auth.ModeOff {
		t.Errorf("auth.mode = %q, want off", cfg.Auth.Mode)
	}
}

func TestTheOverlayChangesOnlyWhatItNames(t *testing.T) {
	clearEnv(t)
	t.Setenv("MAPLELANE_ENV", "production")
	t.Setenv("MAPLELANE_AUTH_SECRET", "test-secret")
	t.Setenv("MAPLELANE_S3_BUCKET", "maplelane-prod")
	t.Setenv("MAPLELANE_GOOGLE_MAPS_KEY", "test-key")

	cfg, err := Load(configDir(t))
	if err != nil {
		t.Fatalf("load production: %v", err)
	}

	if cfg.Storage.Mode != storage.ModeS3 {
		t.Errorf("storage.mode = %q, want s3 from the production overlay", cfg.Storage.Mode)
	}
	if cfg.Auth.Mode != auth.ModeRequired {
		t.Errorf("auth.mode = %q, want required", cfg.Auth.Mode)
	}
	// Not named in the production overlay, so it must come from the base.
	if cfg.Storage.LocalPath != storage.DefaultLocalPath {
		t.Errorf("storage.local_path = %q, want the base value %q",
			cfg.Storage.LocalPath, storage.DefaultLocalPath)
	}
}

func TestEnvironmentBeatsTheFile(t *testing.T) {
	clearEnv(t)
	t.Setenv("MAPLELANE_DB_HOST", "db.internal")
	t.Setenv("MAPLELANE_SERVER_PORT", "9999")

	cfg, err := Load(configDir(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Database.Host != "db.internal" {
		t.Errorf("db.host = %q, want the environment's value", cfg.Database.Host)
	}
	if cfg.Server.Port != "9999" {
		t.Errorf("server.port = %q, want 9999", cfg.Server.Port)
	}
}

// The variable names predate this package. Renaming them would break every
// existing deployment and every README, for nothing.
func TestTheOldEnvironmentNamesStillWork(t *testing.T) {
	clearEnv(t)
	t.Setenv("MAPLELANE_DB_NAME", "other")
	t.Setenv("MAPLELANE_DB_SSLMODE", "require")
	t.Setenv("MAPLELANE_STORAGE_LOCAL_PATH", "/tmp/footage")
	t.Setenv("MAPLELANE_ROUTING_REGION", "us")
	t.Setenv("MAPLELANE_S3_REGION", "us-east-1")

	cfg, err := Load(configDir(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	for _, c := range []struct{ name, got, want string }{
		{"MAPLELANE_DB_NAME", cfg.Database.Name, "other"},
		{"MAPLELANE_DB_SSLMODE", cfg.Database.SSLMode, "require"},
		{"MAPLELANE_STORAGE_LOCAL_PATH", cfg.Storage.LocalPath, "/tmp/footage"},
		{"MAPLELANE_ROUTING_REGION", cfg.Routing.Region, "us"},
		{"MAPLELANE_S3_REGION", cfg.Storage.S3Region, "us-east-1"},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

// A secret that is only ever read from the environment can still be read.
// This is the case Viper's AutomaticEnv gets wrong, which is why bindEnv
// binds every key explicitly.
func TestASecretNoFileMentionsIsStillRead(t *testing.T) {
	clearEnv(t)
	t.Setenv("MAPLELANE_AUTH_SECRET", "from-the-environment")
	t.Setenv("MAPLELANE_DB_PASSWORD", "hunter2")
	t.Setenv("MAPLELANE_GOOGLE_MAPS_KEY", "a-key")

	cfg, err := Load(configDir(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Auth.Secret != "from-the-environment" {
		t.Errorf("auth.secret = %q; a secret bound only by environment was dropped",
			cfg.Auth.Secret)
	}
	if cfg.Database.Password != "hunter2" {
		t.Errorf("db.password = %q", cfg.Database.Password)
	}
	if cfg.Routing.APIKey != "a-key" {
		t.Errorf("google.maps_key = %q", cfg.Routing.APIKey)
	}
}

// The rule the package documentation states, enforced rather than trusted.
func TestNoSecretsInConfigFiles(t *testing.T) {
	dir := configDir(t)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read config dir: %v", err)
	}

	// The leaf of each secret key — "password", "secret", "maps_key" — is
	// what a YAML file would spell.
	leaves := make([]string, 0, len(secretKeys))
	for _, key := range secretKeys {
		parts := strings.Split(key, ".")
		leaves = append(leaves, parts[len(parts)-1])
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}

		for _, line := range strings.Split(string(raw), "\n") {
			// Comments are where the rule is explained, so they may name
			// the keys. Only an actual setting is a leak.
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			key, _, found := strings.Cut(trimmed, ":")
			if !found {
				continue
			}
			for _, leaf := range leaves {
				if strings.TrimSpace(key) == leaf {
					t.Errorf(
						"%s sets %q. Secrets come from the environment only — "+
							"config files are committed, imaged and pasted into issues.",
						entry.Name(), leaf)
				}
			}
		}
	}
}

func TestProductionRefusesToStartWithAuthOff(t *testing.T) {
	cfg := validConfig()
	cfg.Environment = Production
	cfg.Auth.Mode = auth.ModeOff

	err := cfg.Validate()
	if err == nil {
		t.Fatal("a production service with authentication off must not start")
	}
	if !strings.Contains(err.Error(), "auth.mode=off") {
		t.Errorf("error should name the setting, got %v", err)
	}
}

func TestDevelopmentMayHaveAuthOff(t *testing.T) {
	cfg := validConfig()
	cfg.Environment = Development
	cfg.Auth.Mode = auth.ModeOff

	if err := cfg.Validate(); err != nil {
		t.Fatalf("development with auth off is how the apps are built today: %v", err)
	}
}

func TestATypoFailsClosed(t *testing.T) {
	for _, c := range []struct {
		name  string
		apply func(*Config)
	}{
		{"storage mode", func(c *Config) { c.Storage.Mode = storage.Mode("locl") }},
		{"routing mode", func(c *Config) { c.Routing.Mode = routing.Mode("googel") }},
		{"auth mode", func(c *Config) { c.Auth.Mode = auth.Mode("of") }},
		{"ios renderer", func(c *Config) { c.Maps.IOSRenderer = "appel" }},
		{"ios renderer near-miss", func(c *Config) { c.Maps.IOSRenderer = "openstreetmap" }},
		{"android renderer", func(c *Config) { c.Maps.AndroidRenderer = "googel" }},
		{"environment", func(c *Config) { c.Environment = Environment("prod") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := validConfig()
			c.apply(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Errorf("a misspelt %s must refuse to start, not pick a default", c.name)
			}
		})
	}
}

func TestGoogleRoutingWithoutAKeyIsRefused(t *testing.T) {
	cfg := validConfig()
	cfg.Routing.Mode = routing.ModeGoogle
	cfg.Routing.APIKey = ""

	if err := cfg.Validate(); err == nil {
		t.Fatal("google routing with no key fails on the first request; fail at boot instead")
	}
}

func TestS3WithoutABucketIsRefused(t *testing.T) {
	cfg := validConfig()
	cfg.Storage.Mode = storage.ModeS3
	cfg.Storage.S3Bucket = ""

	if err := cfg.Validate(); err == nil {
		t.Fatal("s3 storage with no bucket must not start")
	}
}

// Describe goes into the startup log, which is read by people and shipped
// to log aggregators. It must never carry a secret.
func TestDescribeCarriesNoSecrets(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.Secret = "super-secret-signing-key"
	cfg.Database.Password = "hunter2"
	cfg.Routing.APIKey = "AIzaTestKey"

	described := cfg.Describe()

	for _, secret := range []string{"super-secret-signing-key", "hunter2", "AIzaTestKey"} {
		if strings.Contains(described, secret) {
			t.Errorf("Describe() leaked %q into the startup log: %s", secret, described)
		}
	}
}

// Every renderer the apps can draw must be configurable, or the setting
// silently cannot reach one of them. This caught "osm" being implemented in
// both apps and rejected by the service.
func TestEveryRendererIsAccepted(t *testing.T) {
	for _, renderer := range []string{"apple", "google", "osm", "schematic"} {
		cfg := validConfig()
		cfg.Maps.IOSRenderer = renderer
		if err := cfg.Validate(); err != nil {
			t.Errorf("ios renderer %q rejected: %v", renderer, err)
		}
	}
	for _, renderer := range []string{"google", "osm", "schematic"} {
		cfg := validConfig()
		cfg.Maps.AndroidRenderer = renderer
		if err := cfg.Validate(); err != nil {
			t.Errorf("android renderer %q rejected: %v", renderer, err)
		}
	}
}

// MapKit does not exist on Android, so asking for it there is a mistake
// rather than a preference — and the error should say which.
func TestAndroidCannotAskForMapKit(t *testing.T) {
	cfg := validConfig()
	cfg.Maps.AndroidRenderer = RendererApple

	err := cfg.Validate()
	if err == nil {
		t.Fatal("apple on Android must be refused")
	}
	if !strings.Contains(err.Error(), "MapKit does not exist on Android") {
		t.Errorf("error should explain why, got %v", err)
	}
}

// The platforms are configured separately, which is the whole point.
func TestEachPlatformGetsItsOwnRenderer(t *testing.T) {
	maps := MapsConfig{IOSRenderer: RendererApple, AndroidRenderer: RendererGoogle}

	if got := maps.RendererFor("ios"); got != RendererApple {
		t.Errorf("ios = %q, want apple", got)
	}
	if got := maps.RendererFor("android"); got != RendererGoogle {
		t.Errorf("android = %q, want google", got)
	}
	if got := maps.RendererFor("IOS"); got != RendererApple {
		t.Errorf("platform match should not be case-sensitive, got %q", got)
	}
	// A caller that does not say gets the one answer that is always right.
	for _, unknown := range []string{"", "web", "watchos", "  "} {
		if got := maps.RendererFor(unknown); got != RendererSchematic {
			t.Errorf("platform %q = %q, want schematic", unknown, got)
		}
	}
}

// The licensing check. Google's terms restrict drawing Google Maps content
// on a non-Google map, so this combination is refused rather than shipped
// by accident.
func TestGoogleRoutesOnANonGoogleMapAreRefused(t *testing.T) {
	for _, c := range []struct {
		name        string
		ios, droid  string
		wantRefused bool
	}{
		{"apple tiles on iOS", RendererApple, RendererGoogle, true},
		{"osm tiles on Android", RendererGoogle, RendererOSM, true},
		{"google everywhere", RendererGoogle, RendererGoogle, false},
		// The schematic drawing shows no vendor's basemap at all, so it is
		// not the same question and this check stays out of it.
		{"schematic everywhere", RendererSchematic, RendererSchematic, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Routing.Mode = routing.ModeGoogle
			cfg.Routing.APIKey = "a-key"
			cfg.Maps.IOSRenderer = c.ios
			cfg.Maps.AndroidRenderer = c.droid

			err := cfg.Validate()
			if c.wantRefused && err == nil {
				t.Error("drawing Google routes on another vendor's map must be refused")
			}
			if !c.wantRefused && err != nil {
				t.Errorf("unexpected refusal: %v", err)
			}
		})
	}
}

// The restriction is one-directional: OpenStreetMap data is ODbL and may
// be drawn on anyone's map with attribution. MapKit plus OSRM is the clean
// way to have Apple's map, and nothing should object to it.
func TestOSRMRoutesMayBeDrawnOnAppleMaps(t *testing.T) {
	cfg := validConfig()
	cfg.Routing.Mode = routing.ModeOSRM
	cfg.Maps.IOSRenderer = RendererApple
	cfg.Maps.AndroidRenderer = RendererOSM

	if err := cfg.Validate(); err != nil {
		t.Errorf("OSRM routes on any map are fine: %v", err)
	}
}

// Terms interpretation is the operator's call, not this code's.
func TestTheVendorMixCanBeAllowedDeliberately(t *testing.T) {
	cfg := validConfig()
	cfg.Routing.Mode = routing.ModeGoogle
	cfg.Routing.APIKey = "a-key"
	cfg.Maps.IOSRenderer = RendererApple
	cfg.Maps.AllowMixedVendors = true

	if err := cfg.Validate(); err != nil {
		t.Errorf("an explicit opt-out should be honoured: %v", err)
	}
}

// A config file still carrying the old single setting would be silently
// ignored, and the deployment would draw a map nobody chose.
func TestTheOldSingleRendererSettingIsRefused(t *testing.T) {
	clearEnv(t)
	t.Setenv("MAPLELANE_MAPS_RENDERER", "google")

	_, err := Load(configDir(t))
	if err == nil {
		t.Fatal("maps.renderer is gone; a config still setting it must not boot")
	}
	if !strings.Contains(err.Error(), "maps.ios_renderer") {
		t.Errorf("the error should name the replacement, got %v", err)
	}
}

// The same, from a config file rather than the environment — the likelier
// way an old setting survives an upgrade.
func TestTheOldSettingIsRefusedFromAFileToo(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"),
		[]byte("maps:\n  renderer: google\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(dir)
	if err == nil {
		t.Fatal("a config file still setting maps.renderer must not boot")
	}
	if !strings.Contains(err.Error(), "maps.ios_renderer") {
		t.Errorf("the error should name the replacement, got %v", err)
	}
}

func TestAddress(t *testing.T) {
	cfg := validConfig()
	cfg.Server.Port = "8080"
	if cfg.Address() != ":8080" {
		t.Errorf("Address() = %q, want :8080", cfg.Address())
	}
}

func validConfig() Config {
	return Config{
		Environment: Development,
		Server:      ServerConfig{Port: "8080", ReadTimeout: time.Second, WriteTimeout: time.Second},
		Auth:        AuthConfig{Mode: auth.ModeOff, TokenTTL: time.Hour},
		Storage:     storage.Config{Mode: storage.ModeLocal, LocalPath: "var/footage"},
		Routing:     routing.Config{Mode: routing.ModeLocal, Region: "ca"},
		Maps:        MapsConfig{IOSRenderer: RendererSchematic, AndroidRenderer: RendererSchematic},
		Retention:   RetentionConfig{SweepInterval: 30 * time.Second},
	}
}
