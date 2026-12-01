package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Sn0wo2/CatSync/internal/util"
	"github.com/Sn0wo2/caelum"
)

func (l Log) SlogLevel() (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(l.Level)) {
	case "trace":
		return caelum.LevelTrace, nil
	case "", "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid log.level: %q", l.Level)
	}
}

func (c *Config) Validate() error {
	var errs []error

	if _, err := c.Log.SlogLevel(); err != nil {
		errs = append(errs, err)
	}

	if c.Log.Dir != "" && c.Log.FileFormat == "" {
		errs = append(errs, errors.New("log.fileFormat is required when log.dir is set"))
	}

	if c.Server.Address == "" {
		errs = append(errs, errors.New("server.address is required"))
	}

	if (c.Server.TLS.Cert == "") != (c.Server.TLS.Key == "") {
		errs = append(errs, errors.New("server.tls.cert and server.tls.key must be set together"))
	}

	for i, p := range c.Server.TrustedProxies {
		if _, err := util.ParsePrefix(p); err != nil {
			errs = append(errs, fmt.Errorf("server.trustedProxies[%d]: %w", i, err))
		}
	}

	if c.Server.ProxyHeader != "" && len(c.Server.TrustedProxies) == 0 {
		errs = append(errs, errors.New("server.proxyHeader requires server.trustedProxies"))
	}

	return errors.Join(errs...)
}
