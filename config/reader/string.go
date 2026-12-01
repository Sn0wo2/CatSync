package reader

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sn0wo2/CatSync/internal/util"
)

type StringType string

const (
	StringTypeAuto   StringType = "auto"
	StringTypeString StringType = "string"
	StringTypePath   StringType = "path"
	StringTypeHTTP   StringType = "http"
)

type String struct {
	Type    StringType `json:"type,omitempty" yaml:"type,omitempty"`
	Content string     `json:"content"        yaml:"content"`
}

func (s *String) Read(ctx context.Context) (string, error) {
	if s == nil {
		return "", nil
	}

	t := s.Type
	if t == StringTypeAuto {
		switch c := strings.TrimSpace(s.Content); {
		case strings.HasPrefix(c, "http://") || strings.HasPrefix(c, "https://"):
			t = StringTypeHTTP
		case strings.ContainsAny(c, `\/`) || strings.HasPrefix(c, ".") || filepath.VolumeName(c) != "":
			t = StringTypePath
		}
	}

	switch t {
	case StringTypePath:
		b, err := os.ReadFile(s.Content)

		return string(b), err
	case StringTypeHTTP:
		return fetch(ctx, s.Content)
	case StringTypeAuto, StringTypeString:
	}

	return s.Content, nil
}

func fetch(ctx context.Context, raw string) (string, error) {
	u, err := util.ParseHTTPURL(raw)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("http status %d", resp.StatusCode)
	}

	const limit = 1 << 20

	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && len(b) > limit {
		err = fmt.Errorf("response body exceeds %d bytes", limit)
	}

	return string(b), err
}
