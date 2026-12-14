package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"

	"maplelane/pkg/auth"
	"maplelane/pkg/db"
	"maplelane/pkg/routing"
	"maplelane/pkg/storage"
)

// DefaultDir is where the config files live, relative to the working
// directory the service is started from.
const DefaultDir = "config"

// EnvPrefix is shared with the environment variable names the service has
// used since v0.3.0, so nothing an operator already sets stops working:
// `db.host` is still MAPLELANE_DB_HOST.
const EnvPrefix = "MAPLELANE"

// secretKeys never come from a file.
//
// Each is read from the environment alone, and TestNoSecretsInConfigFiles
// fails if one appears in YAML. A config file is committed to git, baked
// into images and pasted into bug reports; none of those is a place for a
// signing key.
var secretKeys = []string{
	"db.password",
	"auth.secret",
	"google.maps_key",
}

// Load resolves the configuration: defaults, then the base file, then the
// environment overlay, then environment variables.
//
// dir may be empty for DefaultDir. The environment comes from MAPLELANE_ENV
// and defaults to development, which is the only default that can be wrong
// in a safe direction — a production host that forgets to set it gets the
// strict-by-omission checks in Validate rather than production behaviour.
func Load(dir string) (Config, error) {
	if dir == "" {
		dir = envOr("MAPLELANE_CONFIG_DIR", DefaultDir)
	}

	environment := Environment(strings.ToLower(strings.TrimSpace(
		envOr("MAPLELANE_ENV", string(Development)))))
	if !environment.Valid() {
		return Config{}, fmt.Errorf(
			"unknown MAPLELANE_ENV %q, expected development, staging or production",
			environment)
	}

	v := viper.New()
	setDefaults(v)

	v.SetConfigType("yaml")
	v.AddConfigPath(dir)

	// The base file is optional: the defaults above are a complete,
	// runnable configuration, so a checkout with no config directory still
	// starts. A file that exists but does not parse is an error — that is
	// a typo, not an absence.
	v.SetConfigName("config")
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) && !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	v.SetConfigName("config." + string(environment))
	if err := v.MergeInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) && !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("read %s config: %w", environment, err)
		}
	}

	bindEnv(v)

	cfg := Config{
		Environment: environment,
		Server: ServerConfig{
			Port:         v.GetString("server.port"),
			ReadTimeout:  v.GetDuration("server.read_timeout"),
			WriteTimeout: v.GetDuration("server.write_timeout"),
		},
		Database: db.Config{
			Host:     v.GetString("db.host"),
			Port:     v.GetString("db.port"),
			User:     v.GetString("db.user"),
			Password: v.GetString("db.password"),
			Name:     v.GetString("db.name"),
			SSLMode:  v.GetString("db.sslmode"),
		},
		Auth: AuthConfig{
			Mode:             auth.Mode(strings.TrimSpace(v.GetString("auth.mode"))),
			Secret:           strings.TrimSpace(v.GetString("auth.secret")),
			TokenTTL:         v.GetDuration("auth.token_ttl"),
			AccountsRequired: v.GetBool("auth.accounts_required"),
		},
		Storage: storage.Config{
			Mode:             storage.Mode(strings.TrimSpace(v.GetString("storage.mode"))),
			LocalPath:        v.GetString("storage.local_path"),
			S3Bucket:         v.GetString("s3.bucket"),
			S3Region:         v.GetString("s3.region"),
			S3Endpoint:       v.GetString("s3.endpoint"),
			S3ForcePathStyle: v.GetString("s3.endpoint") != "",
		},
		Routing: routing.Config{
			Mode:               routing.Mode(strings.TrimSpace(v.GetString("routing.mode"))),
			APIKey:             strings.TrimSpace(v.GetString("google.maps_key")),
			Region:             v.GetString("routing.region"),
			OSRMBaseURL:        strings.TrimSpace(v.GetString("routing.osrm_url")),
			GoogleTrafficAware: v.GetBool("routing.google_traffic_aware"),
		},
		Maps: MapsConfig{
			IOSRenderer:         strings.TrimSpace(v.GetString("maps.ios_renderer")),
			AndroidRenderer:     strings.TrimSpace(v.GetString("maps.android_renderer")),
			AttributionRequired: v.GetBool("maps.attribution_required"),
			AllowMixedVendors:   v.GetBool("maps.allow_mixed_vendors"),
		},
		Retention: RetentionConfig{
			SweepInterval: v.GetDuration("retention.sweep_interval"),
		},
	}

	// maps.renderer was one setting for both apps until the platforms
	// turned out to want different answers. A config file still carrying it
	// would be silently ignored, and the deployment would draw a map nobody
	// chose — so it is an error rather than a shrug.
	// Both sources: a file still naming it, and an environment variable
	// that is no longer bound to anything and would otherwise vanish.
	if v.IsSet("maps.renderer") || os.Getenv(EnvPrefix+"_MAPS_RENDERER") != "" {
		return Config{}, fmt.Errorf(
			"maps.renderer has been replaced by maps.ios_renderer and " +
				"maps.android_renderer, because the platforms do not have the " +
				"same options")
	}

	// The DB user defaults to the operating system user, which is what a
	// Homebrew Postgres expects locally. Expressed here rather than in the
	// file because the right value differs per machine.
	if cfg.Database.User == "" {
		cfg.Database.User = os.Getenv("USER")
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("config (%s): %w", environment, err)
	}
	return cfg, nil
}

// setDefaults is the full list of settings, and the only list.
//
// Every key the service reads appears here. That makes this function the
// answer to "what can this be told", and it is what lets the environment
// binding below be exhaustive rather than best-effort.
func setDefaults(v *viper.Viper) {
	v.SetDefault("server.port", "8080")
	v.SetDefault("server.read_timeout", "30s")
	v.SetDefault("server.write_timeout", "60s")

	v.SetDefault("db.host", "localhost")
	v.SetDefault("db.port", "5432")
	v.SetDefault("db.user", "")
	v.SetDefault("db.password", "")
	v.SetDefault("db.name", "maplelane")
	v.SetDefault("db.sslmode", "disable")

	v.SetDefault("auth.mode", string(auth.ModeOff))
	v.SetDefault("auth.secret", "")
	v.SetDefault("auth.token_ttl", "1h")
	v.SetDefault("auth.accounts_required", false)

	v.SetDefault("storage.mode", string(storage.ModeLocal))
	v.SetDefault("storage.local_path", storage.DefaultLocalPath)

	v.SetDefault("s3.bucket", "")
	v.SetDefault("s3.region", "ca-central-1")
	v.SetDefault("s3.endpoint", "")

	v.SetDefault("routing.mode", string(routing.ModeLocal))
	v.SetDefault("routing.region", "ca")
	v.SetDefault("routing.osrm_url", "")
	v.SetDefault("routing.google_traffic_aware", false)
	v.SetDefault("google.maps_key", "")

	v.SetDefault("maps.ios_renderer", RendererSchematic)
	v.SetDefault("maps.android_renderer", RendererSchematic)
	v.SetDefault("maps.attribution_required", false)
	v.SetDefault("maps.allow_mixed_vendors", false)

	v.SetDefault("retention.sweep_interval", "30s")
}

// bindEnv maps every key to MAPLELANE_<KEY_WITH_UNDERSCORES>.
//
// Explicit BindEnv rather than AutomaticEnv is a readability choice, not a
// correctness one — both resolve correctly through Get. Naming each
// variable means `grep BindEnv` is not needed to learn what the service
// reads; setDefaults above is the list, and this walks it.
//
// What *is* a correctness constraint is that Load builds its struct with
// explicit Get calls rather than viper.Unmarshal. Unmarshal silently drops
// values that came from the environment — with AutomaticEnv and with
// BindEnv alike, so switching binding style would not rescue it. Measured
// against Viper 1.18.2; if this is ever refactored to Unmarshal, every
// environment variable stops working and only TestEnvironmentBeatsTheFile
// and TestASecretNoFileMentionsIsStillRead will say so.
func bindEnv(v *viper.Viper) {
	replacer := strings.NewReplacer(".", "_")
	for _, key := range v.AllKeys() {
		_ = v.BindEnv(key, EnvPrefix+"_"+strings.ToUpper(replacer.Replace(key)))
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// Describe is the one-line startup log.
//
// It names every choice that changes behaviour and no value that is
// sensitive: modes and hosts, never keys. An operator reading a log should
// be able to tell which configuration is live without being handed a secret.
func (c Config) Describe() string {
	return fmt.Sprintf(
		"env=%s port=%s db=%s/%s auth=%s storage=%s routing=%s "+
			"maps(ios=%s android=%s) sweep=%s",
		c.Environment, c.Server.Port, c.Database.Host, c.Database.Name,
		c.Auth.Mode, c.Storage.Mode, c.Routing.Mode,
		c.Maps.IOSRenderer, c.Maps.AndroidRenderer,
		c.Retention.SweepInterval.Round(time.Second))
}
