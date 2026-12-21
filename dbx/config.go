package dbx

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config describes PostgreSQL connection and pool settings.
// Zero values fall back to: localhost:5432, sslmode=prefer
// and a 5s connect timeout. Invalid or empty pool settings
// keep the default pgx values.
//
// SSLRootCert is a path to the CA certificate used with
// sslmode verify-ca or verify-full. Configure, when set,
// is called by Connect with the final pool config right
// before the pool is created, so it can override anything,
// e.g. AfterConnect or ConnConfig.Tracer.
type Config struct {
	Host        string
	Port        int
	User        string
	Password    string
	Database    string
	SSLMode     string
	SSLRootCert string

	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration

	ConnectTimeout time.Duration

	Configure func(*pgxpool.Config)
}

func (c Config) withDefaults() Config {
	if c.Host == "" {
		c.Host = "localhost"
	}
	if c.Port == 0 {
		c.Port = 5432
	}
	if c.SSLMode == "" {
		c.SSLMode = "prefer"
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = 5 * time.Second
	}
	return c
}

// URL returns the connection string in postgres:// form
// with defaults applied to empty fields.
func (c Config) URL() string {
	c = c.withDefaults()

	q := url.Values{}
	if c.SSLRootCert != "" {
		q.Set("sslrootcert", c.SSLRootCert)
	}
	q.Set("sslmode", c.SSLMode)
	q.Set("connect_timeout", strconv.Itoa(int(math.Ceil(c.ConnectTimeout.Seconds()))))

	u := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:     "/" + c.Database,
		RawQuery: q.Encode(),
	}
	if c.User != "" {
		u.User = url.UserPassword(c.User, c.Password)
	}
	return u.String()
}

// ParseURL parses a postgres:// or postgresql:// connection
// string into Config. Supported query parameters are
// sslmode, sslrootcert and connect_timeout in seconds, any
// other parameter is an error so no setting is silently
// lost.
func ParseURL(s string) (Config, error) {
	u, err := url.Parse(s)
	if err != nil {
		return Config{}, fmt.Errorf("parse database url: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return Config{}, fmt.Errorf("parse database url: unsupported scheme %q", u.Scheme)
	}

	cfg := Config{
		Host:     u.Hostname(),
		Database: strings.TrimPrefix(u.Path, "/"),
	}
	if p := u.Port(); p != "" {
		cfg.Port, err = strconv.Atoi(p)
		if err != nil {
			return Config{}, fmt.Errorf("parse database url: invalid port %q", p)
		}
	}
	if u.User != nil {
		cfg.User = u.User.Username()
		cfg.Password, _ = u.User.Password()
	}

	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return Config{}, fmt.Errorf("parse database url: %w", err)
	}
	for key, values := range query {
		value := values[len(values)-1]
		switch key {
		case "sslmode":
			cfg.SSLMode = value
		case "sslrootcert":
			cfg.SSLRootCert = value
		case "connect_timeout":
			secs, err := strconv.Atoi(value)
			if err != nil || secs < 0 {
				return Config{}, fmt.Errorf("parse database url: invalid connect_timeout %q", value)
			}
			cfg.ConnectTimeout = time.Duration(secs) * time.Second
		default:
			return Config{}, fmt.Errorf("parse database url: unsupported parameter %q", key)
		}
	}
	return cfg, nil
}
