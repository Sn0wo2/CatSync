package action

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/Sn0wo2/CatSync/config"
	"github.com/gofiber/fiber/v3"
)

type builder struct {
	engine    *Engine
	entries   []entry
	labels    map[string]*entry
	dataDir   string
	files     *cache[file]
	upstreams *cache[upstream]
	errs      []error
}

type modifierSet struct {
	guards []guard
	before []fiber.Handler
	after  []fiber.Handler
}

func (e *Engine) build(cfg *config.Config) ([]entry, error) {
	if len(cfg.Actions) == 0 {
		return nil, errors.New("actions is required")
	}

	dataDir, err := filepath.Abs("data")
	if err != nil {
		return nil, err
	}

	b := &builder{
		engine:    e,
		entries:   make([]entry, len(cfg.Actions)),
		labels:    make(map[string]*entry, len(cfg.Actions)),
		dataDir:   dataDir,
		files:     newCache[file](time.Second),
		upstreams: newCache[upstream](30 * time.Second),
	}

	for i, a := range cfg.Actions {
		b.entries[i].index = i

		if a.Label == "" {
			continue
		}

		if _, ok := b.labels[a.Label]; ok {
			b.errorf("actions[%d].label: duplicate label %q", i, a.Label)
		}

		b.labels[a.Label] = &b.entries[i]
	}

	globals := make([]modifierSet, len(cfg.Modifiers))
	for i, m := range cfg.Modifiers {
		globals[i] = b.modifierSet(fmt.Sprintf("modifiers[%d]", i), m)
	}

	for i := range cfg.Actions {
		b.action(i, &cfg.Actions[i], globals)
	}

	b.checkJumps()

	if err := errors.Join(b.errs...); err != nil {
		return nil, err
	}

	last := len(cfg.Actions) - 1
	for i, a := range cfg.Actions[:last] {
		if a.Route == "" {
			e.logger.Info("Config >> action route is empty; action is jump-only", "index", i, "type", a.Type)
		}
	}

	e.logger.Info("Config >> notfound handler is the last action", "index", last, "type", cfg.Actions[last].Type)

	if cfg.Actions[last].Type == config.ActionFile {
		e.logger.Warn("Config >> notfound handler is file action; may leak file contents", "index", last, "type", config.ActionFile)
	}

	return b.entries, nil
}

func (b *builder) action(i int, a *config.Action, globals []modifierSet) {
	where := fmt.Sprintf("actions[%d]", i)
	en := &b.entries[i]

	if a.Route != "" {
		en.re = b.compile(where+".route", a.Route)
	}

	for _, p := range [...]struct {
		t   config.ActionType
		set bool
	}{
		{config.ActionFile, a.File != nil},
		{config.ActionString, a.String != nil},
		{config.ActionServer, a.Server != nil},
		{config.ActionReload, a.Reload != nil},
	} {
		if p.set && p.t != a.Type {
			b.errorf("%s.%s: payload does not match action type %q", where, p.t, a.Type)
		}
	}

	var (
		handler fiber.Handler
		payload config.Modifiers
	)

	switch a.Type {
	case config.ActionFile:
		if a.File == nil {
			b.errorf("%s.file is required", where)

			return
		}

		handler, payload = b.fileHandler(where+".file", a.File), a.File.Modifiers
	case config.ActionString:
		s := cmp.Or(a.String, &config.ActionStringData{})
		handler, payload = b.stringHandler(where+".string", s), s.Modifiers
	case config.ActionServer:
		if a.Server == nil {
			b.errorf("%s.server is required", where)

			return
		}

		handler, payload = b.serverHandler(where+".server", a.Server), a.Server.Modifiers
	case config.ActionReload:
		handler, payload = b.reloadHandler(), cmp.Or(a.Reload, &config.ActionReloadData{}).Modifiers
	default:
		b.errorf("%s.type: invalid action type %q", where, a.Type)

		return
	}

	sets := []modifierSet{b.modifierSet(where, a.Modifiers), b.modifierSet(where+"."+string(a.Type), payload)}
	if !a.SkipGlobalModifiers {
		sets = slices.Concat(globals, sets)
	}

	for _, set := range sets {
		en.guards = append(en.guards, set.guards...)
		en.steps = append(en.steps, set.before...)
	}

	en.steps = append(en.steps, handler)

	for _, set := range sets {
		en.steps = append(en.steps, set.after...)
	}
}

func (b *builder) modifierSet(where string, m config.Modifiers) modifierSet {
	var set modifierSet

	if m.Auth != nil {
		set.guards = append(set.guards, b.authGuard(where+".actionModifierAuth", m.Auth))
	}

	if m.Status != nil {
		set.before = append(set.before, b.statusStep(where+".actionModifierStatus", m.Status))
	}

	if m.ResponseHeader != nil {
		set.before = append(set.before, b.headerStep(where+".actionModifierResponseHeader", m.ResponseHeader))
	}

	if m.Version != nil {
		set.after = append(set.after, b.versionStep(where+".actionModifierVersion", m.Version))
	}

	if m.Age != nil {
		set.before = append(set.before, func(c fiber.Ctx) error {
			c.Request().Header.Del(fiber.HeaderIfModifiedSince)

			return nil
		})
		set.after = append(set.after, b.ageStep(where+".actionModifierAge", m.Age))
	}

	return set
}

func (b *builder) checkJumps() {
	const visiting, done = 1, 2

	state := make([]int, len(b.entries))

	var visit func(int) int

	visit = func(i int) int {
		switch state[i] {
		case visiting:
			return i
		case done:
			return -1
		}

		state[i] = visiting

		for _, g := range b.entries[i].guards {
			if g.target != nil {
				if j := visit(g.target.index); j >= 0 {
					return j
				}
			}
		}

		state[i] = done

		return -1
	}

	for i := range b.entries {
		if j := visit(i); j >= 0 {
			b.errorf("actions[%d]: auth fallback jumps form a loop", j)

			return
		}
	}
}

func (b *builder) compile(where, pattern string) *regexp.Regexp {
	_, err := regexp.Compile(pattern)
	if err == nil {
		var re *regexp.Regexp
		if re, err = regexp.Compile("^(?:" + pattern + ")$"); err == nil {
			return re
		}
	}

	b.errorf("%s: %w", where, err)

	return nil
}

func (b *builder) errorf(format string, args ...any) {
	b.errs = append(b.errs, fmt.Errorf(format, args...))
}

func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)

	return err == nil && rel != "." && filepath.IsLocal(rel)
}
