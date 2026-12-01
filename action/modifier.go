package action

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/armor"
	"github.com/Sn0wo2/CatSync/config"
	"github.com/Sn0wo2/CatSync/internal/util"
	"github.com/gofiber/fiber/v3"
	"github.com/jellydator/ttlcache/v3"
	"golang.org/x/sync/singleflight"
)

const upstreamHeader = "$[UPSTREAM_HEADER]"

type upstream struct {
	status int
	header http.Header
}

type upstreamKey string

type rule struct {
	key string
	res []*regexp.Regexp
}

func (b *builder) authGuard(where string, m *config.ActionModifierAuth) guard {
	query := make(map[string][]string, len(m.Query))
	for k, v := range m.Query {
		query[k] = []string{v}
	}

	headers, queries := b.rules(where+".header", m.Header), b.rules(where+".query", query)

	checkIP := len(m.IPAllowlist) > 0 || m.IPAllowlistFile != nil
	list := m.IPAllowlist

	if m.IPAllowlistFile != nil {
		s, err := m.IPAllowlistFile.Read(context.Background())
		if err != nil {
			b.errorf("%s.ipAllowlistFile: %w", where, err)
		}

		list = slices.Concat(list, strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }))
	}

	var allowed []netip.Prefix

	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" || strings.HasPrefix(s, "#") {
			continue
		}

		p, err := util.ParsePrefix(s)
		if err != nil {
			b.errorf("%s.ipAllowlist: %w", where, err)
		}

		allowed = append(allowed, p)
	}

	logger := b.engine.logger

	return guard{
		target: b.fallback(where+".fallback", m.Fallback),
		allow: func(c fiber.Ctx) bool {
			if checkIP {
				addr, err := netip.ParseAddr(c.IP())
				if err != nil || !slices.ContainsFunc(allowed, func(p netip.Prefix) bool { return p.Contains(addr.Unmap()) }) {
					logger.Info("Auth >> IP not allowed", "ctx", util.LazyFiberContext{Ctx: c})

					return false
				}
			}

			for _, r := range headers {
				values := c.Request().Header.PeekAll(r.key)
				if len(values) == 0 {
					logger.Info("Auth >> Header missing", "header", r.key, "ctx", util.LazyFiberContext{Ctx: c})

					return false
				}

				if !slices.ContainsFunc(values, func(v []byte) bool {
					return slices.ContainsFunc(r.res, func(re *regexp.Regexp) bool { return re.Match(v) })
				}) {
					logger.Info("Auth >> Header value not matched", "header", r.key, "ctx", util.LazyFiberContext{Ctx: c})

					return false
				}
			}

			for _, r := range queries {
				if args := c.Request().URI().QueryArgs(); !args.Has(r.key) || !r.res[0].Match(args.Peek(r.key)) {
					logger.Info("Auth >> Query value not matched", "key", r.key, "ctx", util.LazyFiberContext{Ctx: c})

					return false
				}
			}

			return true
		},
	}
}

func (b *builder) rules(where string, m map[string][]string) []rule {
	rules := make([]rule, 0, len(m))

	for _, k := range slices.Sorted(maps.Keys(m)) {
		r := rule{key: k}

		if len(m[k]) == 0 {
			b.errorf("%s[%q]: at least one pattern is required", where, k)
		}

		for i, p := range m[k] {
			if p = strings.TrimSpace(p); p == "" {
				b.errorf("%s[%q][%d]: pattern is empty", where, k, i)
			}

			r.res = append(r.res, b.compile(fmt.Sprintf("%s[%q][%d]", where, k, i), p))
		}

		rules = append(rules, r)
	}

	return rules
}

func (b *builder) fallback(where string, f config.ActionModifierAuthFallback) *entry {
	switch f.Type {
	case config.AuthFallbackNext:
		return nil
	case config.AuthFallbackJump:
		if f.JumpLabel != "" {
			target, ok := b.labels[f.JumpLabel]
			if !ok {
				b.errorf("%s.jumpLabel: label %q not found", where, f.JumpLabel)
			}

			return target
		}

		if f.JumpTo < 0 || f.JumpTo >= len(b.entries) {
			b.errorf("%s.jumpTo: index %d out of range", where, f.JumpTo)

			return nil
		}

		return &b.entries[f.JumpTo]
	default:
		b.errorf("%s.type: invalid fallback type %q", where, f.Type)

		return nil
	}
}

func (b *builder) statusStep(where string, m *config.ActionModifierStatus) fiber.Handler {
	if (m.Status != 0 || m.Upstream == "") && (m.Status < 100 || m.Status > 599) {
		b.errorf("%s.status: invalid status code %d", where, m.Status)
	}

	if m.Upstream == "" {
		return func(c fiber.Ctx) error {
			c.Status(m.Status)

			return nil
		}
	}

	url := b.upstreamURL(where+".upstream", m.Upstream)

	return func(c fiber.Ctx) error {
		u, err := b.fetch(c, url)
		if err != nil {
			return err
		}

		if u.status < 100 || u.status > 599 {
			return fmt.Errorf("invalid upstream status code: %d", u.status)
		}

		c.Status(u.status)

		return nil
	}
}

func (b *builder) headerStep(where string, m *config.ActionModifierResponseHeader) fiber.Handler {
	keys := slices.Sorted(maps.Keys(m.Header))

	var url string
	if m.Upstream != "" {
		url = b.upstreamURL(where+".upstream", m.Upstream)
	}

	for _, k := range keys {
		if v := m.Header[k]; len(v) == 1 && v[0] == upstreamHeader && m.Upstream == "" {
			b.errorf("%s.header[%q]: %s requires upstream", where, k, upstreamHeader)
		}
	}

	return func(c fiber.Ctx) error {
		var up http.Header

		for _, k := range keys {
			values := m.Header[k]

			if len(values) == 1 && values[0] == upstreamHeader {
				if up == nil {
					u, err := b.fetch(c, url)
					if err != nil {
						return fmt.Errorf("fetch upstream error: %w", err)
					}

					up = u.header
				}

				values = up.Values(k)
			}

			for _, v := range values {
				c.Response().Header.Add(k, v)
			}
		}

		return nil
	}
}

func (b *builder) versionStep(where string, m *config.ActionModifierVersion) fiber.Handler {
	if m.Placeholder == "" {
		b.errorf("%s.placeholder is required", where)
	}

	placeholder, value := []byte(m.Placeholder), util.Version()

	return func(c fiber.Ctx) error {
		h := &c.Response().Header

		var keys []string

		for k, v := range h.All() {
			if bytes.Contains(v, placeholder) && !slices.Contains(keys, string(k)) {
				keys = append(keys, string(k))
			}
		}

		var lines [][2]string

		for k, v := range h.All() {
			if slices.Contains(keys, string(k)) {
				lines = append(lines, [2]string{string(k), strings.ReplaceAll(string(v), m.Placeholder, value)})
			}
		}

		for _, k := range keys {
			h.Del(k)
		}

		for _, l := range lines {
			h.Add(l[0], l[1])
		}

		return nil
	}
}

func (b *builder) ageStep(where string, m *config.ActionModifierAge) fiber.Handler {
	if len(m.Recipients) == 0 {
		b.errorf("%s.recipients: at least one recipient is required", where)
	}

	var recipients []age.Recipient

	for i, r := range m.Recipients {
		key, err := r.Read(context.Background())
		if err != nil {
			b.errorf("%s.recipients[%d]: %w", where, i, err)

			continue
		}

		parsed, err := parseRecipients(key)
		if err != nil {
			b.errorf("%s.recipients[%d]: %w", where, i, err)
		}

		recipients = append(recipients, parsed...)
	}

	armored := m.Armor == nil || *m.Armor

	contentType := fiber.MIMEOctetStream
	if armored {
		contentType = fiber.MIMETextPlainCharsetUTF8
	}

	return func(c fiber.Ctx) error {
		resp := c.Response()
		resp.Header.Del(fiber.HeaderLastModified)

		if resp.SkipBody && resp.Header.ContentLength() > 0 {
			resp.Header.Del(fiber.HeaderContentLength)
			resp.Header.SetContentType(contentType)

			return nil
		}

		if resp.IsBodyStream() && resp.Header.ContentLength() == 0 || !resp.IsBodyStream() && len(resp.Body()) == 0 {
			return nil
		}

		var (
			buf bytes.Buffer
			aw  io.WriteCloser
			dst io.Writer = &buf
		)

		if armored {
			aw = armor.NewWriter(&buf)
			dst = aw
		}

		w, err := age.Encrypt(dst, recipients...)
		if err != nil {
			return fmt.Errorf("age encrypt error: %w", err)
		}

		if err := resp.BodyWriteTo(w); err != nil {
			return fmt.Errorf("age write error: %w", err)
		}

		if err := w.Close(); err != nil {
			return fmt.Errorf("age close error: %w", err)
		}

		if armored {
			if err := aw.Close(); err != nil {
				return fmt.Errorf("age armor close error: %w", err)
			}
		}

		resp.Header.SetContentType(contentType)
		resp.SetBodyRaw(buf.Bytes())

		return nil
	}
}

func parseRecipients(s string) ([]age.Recipient, error) {
	var recipients []age.Recipient

	for i, line := range strings.Split(s, "\n") {
		var (
			r   age.Recipient
			err error
		)

		switch line = strings.TrimSpace(line); {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "ssh-"):
			r, err = agessh.ParseRecipient(line)
		case strings.HasPrefix(line, "age1pq1"):
			r, err = age.ParseHybridRecipient(line)
		case strings.HasPrefix(line, "age1"):
			r, err = age.ParseX25519Recipient(line)
		default:
			err = errors.New("unknown recipient type")
		}

		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}

		recipients = append(recipients, r)
	}

	if len(recipients) == 0 {
		return nil, errors.New("no recipients found")
	}

	return recipients, nil
}

func (b *builder) upstreamURL(where, raw string) string {
	u, err := util.ParseHTTPURL(raw)
	if err != nil {
		b.errorf("%s: %w", where, err)

		return ""
	}

	return u.String()
}

func (b *builder) fetch(c fiber.Ctx, url string) (upstream, error) {
	if u, ok := c.Locals(upstreamKey(url)).(upstream); ok {
		return u, nil
	}

	u, err := b.upstreams.get(url, func() (upstream, error) {
		req, err := http.NewRequestWithContext(c.Context(), http.MethodGet, url, nil)
		if err != nil {
			return upstream{}, err
		}

		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			return upstream{}, err
		}

		defer func() { _ = resp.Body.Close() }()

		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))

		return upstream{status: resp.StatusCode, header: resp.Header}, nil
	})
	if err == nil {
		c.Locals(upstreamKey(url), u)
	}

	return u, err
}

type cache[V any] struct {
	items *ttlcache.Cache[string, V]
	group singleflight.Group
}

func newCache[V any](ttl time.Duration) *cache[V] {
	return &cache[V]{items: ttlcache.New(ttlcache.WithTTL[string, V](ttl), ttlcache.WithDisableTouchOnHit[string, V]())}
}

func (c *cache[V]) get(key string, load func() (V, error)) (V, error) {
	if item := c.items.Get(key); item != nil {
		return item.Value(), nil
	}

	v, err, _ := c.group.Do(key, func() (any, error) {
		if item := c.items.Get(key); item != nil {
			return item.Value(), nil
		}

		c.items.DeleteExpired()

		v, err := load()
		if err == nil {
			c.items.Set(key, v, ttlcache.DefaultTTL)
		}

		return v, err
	})

	value, _ := v.(V)

	return value, err
}
