package action

import (
	"log/slog"
	"reflect"
	"regexp"
	"sync"
	"sync/atomic"

	"github.com/Sn0wo2/CatSync/config"
	"github.com/gofiber/fiber/v3"
)

type Engine struct {
	path    string
	logger  *slog.Logger
	log     config.Log
	server  config.Server
	mu      sync.Mutex
	entries atomic.Pointer[[]entry]
}

type entry struct {
	index  int
	re     *regexp.Regexp
	guards []guard
	steps  []fiber.Handler
}

type guard struct {
	allow  func(fiber.Ctx) bool
	target *entry
}

func New(cfg *config.Config, path string, logger *slog.Logger) (*Engine, error) {
	e := &Engine{path: path, logger: logger, log: cfg.Log, server: cfg.Server}

	entries, err := e.build(cfg)
	if err != nil {
		return nil, err
	}

	e.entries.Store(&entries)

	return e, nil
}

func (e *Engine) Handle(c fiber.Ctx) error {
	entries := *e.entries.Load()
	path := c.Path()

	for i := range entries {
		if en := &entries[i]; en.re != nil && en.re.MatchString(path) {
			if handled, err := en.serve(c); handled {
				return err
			}
		}
	}

	if handled, err := entries[len(entries)-1].serve(c); handled {
		return err
	}

	return c.Next()
}

func (e *Engine) reload() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cfg, _, err := config.Loader.Load(e.path)
	if err != nil {
		return err
	}

	entries, err := e.build(cfg)
	if err != nil {
		return err
	}

	if cfg.Log != e.log || !reflect.DeepEqual(cfg.Server, e.server) {
		e.logger.Warn("Config >> log and server settings take effect only after a restart")
	}

	e.entries.Store(&entries)

	return nil
}

func (en *entry) serve(c fiber.Ctx) (bool, error) {
	for _, g := range en.guards {
		if !g.allow(c) {
			if g.target == nil {
				return false, nil
			}

			return g.target.serve(c)
		}
	}

	for _, step := range en.steps {
		if err := step(c); err != nil {
			return true, err
		}
	}

	return true, nil
}
