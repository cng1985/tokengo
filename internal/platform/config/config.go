package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	common "git.nbsaas.com/cng1985/go-common/config"
	"gopkg.in/yaml.v3"
)

type Settings struct {
	Base, Dir, Data, Profile string `yaml:"-"`
	Database                 common.DatabaseConfig
	Server                   struct {
		Host      string
		Port      int
		Header    time.Duration `yaml:"read_header_timeout"`
		Shutdown  time.Duration `yaml:"shutdown_timeout"`
		Request   time.Duration `yaml:"request_timeout"`
		SSE       time.Duration `yaml:"sse_timeout"`
		Idle      time.Duration `yaml:"idle_timeout"`
		MaxHeader int           `yaml:"max_header_bytes"`
		MaxBody   int64         `yaml:"max_body_bytes"`
		Proxies   []string      `yaml:"trusted_proxies"`
	}
	Auth struct {
		Enabled bool
		TTL     time.Duration `yaml:"session_ttl"`
	}
	Logging struct{ Level, Format string }
}

func path(base, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(base, name)
}
func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
func read(file string, out any) error {
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("invalid configuration: %s", filepath.Base(file))
	}
	return nil
}
func Load(args []string) (*Settings, error) {
	c := new(Settings)
	fs := flag.NewFlagSet("tokengo", flag.ContinueOnError)
	fs.StringVar(&c.Base, "base-dir", env("APP_BASE_DIR", "."), "application root")
	fs.StringVar(&c.Dir, "config-dir", env("APP_CONFIG_DIR", "configs"), "config directory")
	fs.StringVar(&c.Data, "data-dir", env("APP_DATA_DIR", "data"), "data directory")
	fs.StringVar(&c.Profile, "profile", os.Getenv("APP_PROFILE"), "dev or pro")
	if e := fs.Parse(args); e != nil {
		return nil, e
	}
	if fs.NArg() != 0 || c.Profile != "" && c.Profile != "dev" && c.Profile != "pro" {
		return nil, errors.New("invalid arguments or profile")
	}
	var e error
	c.Base, e = filepath.Abs(c.Base)
	if e != nil {
		return nil, e
	}
	c.Dir = path(c.Base, c.Dir)
	c.Data = path(c.Base, c.Data)
	if e = read(filepath.Join(c.Dir, "application.yaml"), c); e != nil {
		return nil, e
	}
	if c.Profile != "" {
		if e = read(filepath.Join(c.Dir, "application-"+c.Profile+".yaml"), c); e != nil {
			return nil, e
		}
	}
	s := &c.Server
	if a := os.Getenv("LISTEN_ADDR"); a != "" {
		var p string
		s.Host, p, e = net.SplitHostPort(a)
		if e != nil {
			return nil, e
		}
		s.Port, e = strconv.Atoi(p)
		if e != nil {
			return nil, e
		}
	}
	for _, name := range []string{"APP_SERVER_HOST", "APP_LOGGING_LEVEL", "APP_LOGGING_FORMAT", "GITGO_DB_DSN", "GITGO_DB_PASSWORD"} {
		if v, ok := os.LookupEnv(name); ok && v == "" {
			return nil, fmt.Errorf("empty %s", name)
		}
	}
	s.Host = env("APP_SERVER_HOST", s.Host)
	c.Logging.Format = env("APP_LOGGING_FORMAT", c.Logging.Format)
	if c.Logging.Format != "json" && c.Logging.Format != "text" {
		return nil, errors.New("invalid log format")
	}
	c.Logging.Level = env("APP_LOGGING_LEVEL", c.Logging.Level)
	for k, v := range map[string]any{"SERVER_PORT": &s.Port, "SERVER_READ_HEADER_TIMEOUT": &s.Header, "SERVER_IDLE_TIMEOUT": &s.Idle, "SERVER_SHUTDOWN_TIMEOUT": &s.Shutdown, "SERVER_REQUEST_TIMEOUT": &s.Request, "SERVER_SSE_TIMEOUT": &s.SSE, "SERVER_MAX_HEADER_BYTES": &s.MaxHeader, "SERVER_MAX_BODY_BYTES": &s.MaxBody, "AUTH_ENABLED": &c.Auth.Enabled, "AUTH_SESSION_TTL": &c.Auth.TTL} {
		if val, ok := os.LookupEnv("APP_" + k); ok {
			var err error
			switch dest := v.(type) {
			case *bool:
				if val != "true" && val != "false" {
					return nil, errors.New("invalid boolean")
				}
				*dest = val == "true"
			case *time.Duration:
				*dest, err = time.ParseDuration(val)
			case *int:
				*dest, err = strconv.Atoi(val)
			case *int64:
				*dest, err = strconv.ParseInt(val, 10, 64)
			}
			if err != nil {
				return nil, fmt.Errorf("invalid APP_%s", k)
			}
		}
	}
	if v, ok := os.LookupEnv("APP_SERVER_TRUSTED_PROXIES"); ok {
		if !strings.HasPrefix(strings.TrimSpace(v), "[") || json.Unmarshal([]byte(v), &s.Proxies) != nil {
			return nil, errors.New("invalid trusted proxies")
		}
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return nil, errors.New("invalid log level")
	}
	if !c.Auth.Enabled || c.Auth.TTL < time.Second || s.Port < 1 || s.Port > 65535 || s.Header <= 0 || s.Idle <= 0 || s.Request <= 0 || s.Shutdown <= 0 || s.SSE <= 0 || s.MaxHeader <= 0 || s.MaxBody <= 0 {
		return nil, errors.New("invalid server or auth configuration")
	}
	d := &c.Database
	file := env("GITGO_DB_CONFIG", d.ConfigFile)
	if file != "" {
		if filepath.Base(file) != file {
			return nil, errors.New("invalid database file")
		}
		var standalone struct{ Database common.DatabaseConfig }
		if e := read(filepath.Join(c.Dir, file), &standalone); e != nil {
			return nil, e
		}
		*d = standalone.Database
	}
	if driver := os.Getenv("GITGO_DB_DRIVER"); driver != "" && driver != d.Driver {
		if file != "" && os.Getenv("GITGO_DB_DSN") == "" {
			return nil, errors.New("driver override requires DSN")
		}
		d.Driver = driver
		d.Pool = common.PoolConfig{}
		d.DSN = ""
	}
	d.DSN = env("GITGO_DB_DSN", d.DSN)
	d.DataDir = c.Data
	switch d.Driver {
	case "sqlite":
		p := d.SQLite.Path
		if d.DSN == "" && p != ":memory:" && !strings.HasPrefix(p, "file:") {
			if p == "" {
				return nil, errors.New("missing sqlite path")
			}
			d.SQLite.Path = path(c.Data, p)
		}
	case "mysql":
		d.MySQL.Password = env("GITGO_DB_PASSWORD", d.MySQL.Password)
	case "postgres":
		d.Postgres.Password = env("GITGO_DB_PASSWORD", d.Postgres.Password)
		d.PostgreSQL.Password = env("GITGO_DB_PASSWORD", d.PostgreSQL.Password)
	case "sqlserver":
		d.SQLServer.Password = env("GITGO_DB_PASSWORD", d.SQLServer.Password)
	default:
		return nil, errors.New("unsupported database driver")
	}
	return c, nil
}
