package action

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Sn0wo2/CatSync/config"
	"github.com/Sn0wo2/CatSync/internal/util"
	"github.com/gofiber/fiber/v3"
)

type file struct {
	body        []byte
	contentType string
}

func (b *builder) stringHandler(where string, s *config.ActionStringData) fiber.Handler {
	content, err := s.Content.Read(context.Background())
	if err != nil {
		b.errorf("%s.content: %w", where, err)
	}

	logger := b.engine.logger

	return func(c fiber.Ctx) error {
		logger.Info("Action >> Serve String", "ctx", util.LazyFiberContext{Ctx: c})

		return c.SendString(content)
	}
}

func (b *builder) fileHandler(where string, f *config.ActionFileData) fiber.Handler {
	path, err := filepath.Abs(f.Path)
	if err != nil || !inside(b.dataDir, path) {
		b.errorf("%s.path: %q is not inside the data directory", where, f.Path)
	}

	logger := b.engine.logger

	return func(c fiber.Ctx) error {
		data, err := b.files.get(path, func() (file, error) {
			body, err := os.ReadFile(path) //nolint:gosec // path is validated to be inside the data directory
			if errors.Is(err, fs.ErrNotExist) {
				body = []byte("CatSync!\n")
				if err = createFile(path, body); errors.Is(err, fs.ErrExist) {
					body, err = os.ReadFile(path) //nolint:gosec // path is validated to be inside the data directory
				}
			}

			return file{body: body, contentType: http.DetectContentType(body)}, err
		})
		if err != nil {
			return fmt.Errorf("failed to read file: %w", err)
		}

		if !f.DontSetContentType {
			c.Set(fiber.HeaderContentType, data.contentType)
		}

		logger.Info("Action >> Serve File", "path", f.Path, "ctx", util.LazyFiberContext{Ctx: c})

		return c.Send(data.body)
	}
}

func createFile(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // path is validated to be inside the data directory
	if err != nil {
		return err
	}

	_, err = f.Write(body)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}

	return err
}

func (b *builder) serverHandler(where string, s *config.ActionServerData) fiber.Handler {
	dir := filepath.Join(b.dataDir, s.Directory)
	if !inside(filepath.Join(b.dataDir, "server"), dir) {
		b.errorf("%s.directory: %q must be a subdirectory of data/server", where, s.Directory)
	}

	index := s.IndexFiles
	if len(index) == 0 {
		index = []string{"index.html", "index.htm"}
	}

	for i, name := range index {
		if !filepath.IsLocal(name) {
			b.errorf("%s.indexFiles[%d]: %q is not a local file name", where, i, name)
		}
	}

	page := config.DefaultNotFoundHTML

	if s.NotFoundHTML != nil {
		var err error
		if page, err = s.NotFoundHTML.Read(context.Background()); err != nil {
			b.errorf("%s.notFoundHTML: %w", where, err)
		}
	}

	logger := b.engine.logger

	return func(c fiber.Ctx) error {
		rel := strings.TrimPrefix(c.Path(), "/")

		path, status := lookup(dir, filepath.FromSlash(rel), index)
		if path != "" {
			err := c.SendFile(path)
			if fe, ok := errors.AsType[*fiber.Error](err); !ok || fe.Code != fiber.StatusNotFound {
				logger.Info("Action >> Serve Server", "dir", s.Directory, "file", rel, "ctx", util.LazyFiberContext{Ctx: c})

				return err
			}

			status = fiber.StatusNotFound
		}

		c.Status(status).Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		logger.Info("Action >> Serve Server", "dir", s.Directory, "file", rel, "ctx", util.LazyFiberContext{Ctx: c})

		return c.SendString(page)
	}
}

func lookup(dir, rel string, index []string) (string, int) {
	if rel != "" && !filepath.IsLocal(rel) {
		return "", fiber.StatusForbidden
	}

	path := filepath.Join(dir, rel)

	info, err := os.Stat(path)

	switch {
	case errors.Is(err, fs.ErrPermission):
		return "", fiber.StatusForbidden
	case err != nil:
		return "", fiber.StatusNotFound
	case !info.IsDir():
		return path, 0
	}

	for _, name := range index {
		if info, err := os.Stat(filepath.Join(path, name)); err == nil && !info.IsDir() {
			return filepath.Join(path, name), 0
		}
	}

	return "", fiber.StatusForbidden
}

func (b *builder) reloadHandler() fiber.Handler {
	e := b.engine

	return func(c fiber.Ctx) error {
		if err := e.reload(); err != nil {
			c.Status(fiber.StatusInternalServerError)
			e.logger.Error("Action >> Reload Config Failed", "error", err, "ctx", util.LazyFiberContext{Ctx: c})

			return c.SendString("Config reload failed")
		}

		e.logger.Info("Action >> Reload Config Success", "ctx", util.LazyFiberContext{Ctx: c})

		return c.SendString("Config reloaded successfully")
	}
}
