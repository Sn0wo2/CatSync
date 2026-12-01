package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Sn0wo2/CatSync/action"
	"github.com/Sn0wo2/CatSync/config"
	"github.com/Sn0wo2/CatSync/internal/util"
	"github.com/Sn0wo2/caelum"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	recoverer "github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/prometheus/common/version"
	"gopkg.in/natefinch/lumberjack.v2"
)

func main() {
	configPath := flag.String("config", "./data/config.yml", "Path to the configuration file")
	check := flag.Bool("check", false, "Validate configuration and exit")
	showVersion := flag.Bool("version", false, "Print version and exit")

	flag.BoolVar(check, "c", false, "Validate configuration and exit")
	flag.CommandLine.SetOutput(os.Stdout)

	flag.Usage = func() {
		fmt.Println("Usage: CatSync [options]")
		flag.PrintDefaults()
	}

	flag.Parse()

	if *showVersion {
		fmt.Println(version.Print("CatSync"))

		return
	}

	cfg, path, err := config.Loader.Load(*configPath)
	missing := errors.Is(err, fs.ErrNotExist)

	if *check {
		if missing {
			err = errors.New("config file not found")
		} else if err == nil {
			_, err = action.New(cfg, path, slog.New(slog.DiscardHandler))
		}

		if err != nil {
			fmt.Fprintf(os.Stderr, "CONFIGURATION ERROR: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("OK - %s\nConfiguration is valid\n", path)

		return
	}

	if missing {
		if err = config.Loader.Save(config.Loader.Default, path); err == nil {
			cfg, path, err = config.Loader.Load(path)
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "CONFIGURATION ERROR: %v\n", err)
		os.Exit(1)
	}

	level, _ := cfg.Log.SlogLevel()
	targets := []caelum.Target{{Format: caelum.Compact, ShowSource: true, TimeFormat: "2006-01-02 15:04:05"}}

	var logFile *lumberjack.Logger

	if cfg.Log.Dir != "" {
		if err := os.MkdirAll(cfg.Log.Dir, 0o750); err != nil {
			fmt.Fprintf(os.Stderr, "failed to create log directory: %v\n", err)
			os.Exit(1)
		}

		logFile = &lumberjack.Logger{
			Filename:   filepath.Join(cfg.Log.Dir, time.Now().Format(cfg.Log.FileFormat)),
			MaxSize:    10,
			MaxBackups: 5,
			MaxAge:     30,
			Compress:   true,
		}
		targets = append(targets, caelum.Target{Writer: logFile, Format: caelum.JSON, ShowSource: true})
	}

	logger := caelum.New(caelum.Config{Level: level, Targets: targets}).Logger

	if missing {
		logger.Info("Using default config", "path", path)
	} else {
		logger.Info("Config loaded", "path", path)
	}

	err = serve(cfg, path, logger)
	if err != nil {
		logger.Error("Server failed", "error", err)
	}

	if logFile != nil {
		_ = logFile.Close()
	}

	if err != nil {
		os.Exit(1)
	}
}

func serve(cfg *config.Config, path string, logger *slog.Logger) error {
	engine, err := action.New(cfg, path, logger)
	if err != nil {
		return err
	}

	proxies := make([]string, len(cfg.Server.TrustedProxies))
	for i, p := range cfg.Server.TrustedProxies {
		prefix, _ := util.ParsePrefix(p)
		proxies[i] = prefix.String()
	}

	app := fiber.New(fiber.Config{
		AppName: "CatSync",
		ErrorHandler: func(c fiber.Ctx, err error) error {
			c.Response().Header.Del(fiber.HeaderContentEncoding)

			if _, ok := errors.AsType[*fiber.Error](err); ok {
				return fiber.DefaultErrorHandler(c, err)
			}

			traceID := rand.Text()
			logger.Error("EH >> Unhandled error", "error", err, "traceID", traceID, "ctx", util.LazyFiberContext{Ctx: c})

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"msg":  "oops, something went wrong",
				"data": fiber.Map{"traceID": traceID},
			})
		},
		TrustProxy:         true,
		TrustProxyConfig:   fiber.TrustProxyConfig{Proxies: proxies},
		ProxyHeader:        cmp.Or(cfg.Server.ProxyHeader, fiber.HeaderXForwardedFor),
		EnableIPValidation: true,
		UnescapePath:       true,
		IdleTimeout:        5 * time.Second,
		ReadTimeout:        10 * time.Second,
		WriteTimeout:       10 * time.Second,
	})
	app.Use(recoverer.New(), compress.New(compress.Config{Level: compress.LevelBestSpeed}), engine.Handle)

	logger.Info("Starting CatSync...", "version", util.Version(), "addr", cfg.Server.Address)

	if cfg.Server.TLS.Cert == "" {
		logger.Warn("TLS is not enabled (no cert/key)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listen := make(chan error, 1)

	go func() {
		listen <- app.Listen(cfg.Server.Address, fiber.ListenConfig{CertFile: cfg.Server.TLS.Cert, CertKeyFile: cfg.Server.TLS.Key})
	}()

	select {
	case err := <-listen:
		return err
	case <-ctx.Done():
		logger.Info("Shutting down server...")

		return app.ShutdownWithTimeout(10 * time.Second)
	}
}
