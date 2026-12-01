package util

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
)

var loggedHeaders = []string{
	fiber.HeaderAccept,
	fiber.HeaderAcceptEncoding,
	fiber.HeaderAcceptLanguage,
	fiber.HeaderConnection,
	fiber.HeaderContentLength,
	fiber.HeaderContentType,
	fiber.HeaderHost,
	fiber.HeaderUserAgent,
	fiber.HeaderXForwardedFor,
}

type LazyFiberContext struct{ fiber.Ctx }

func (c LazyFiberContext) LogValue() slog.Value {
	var sb strings.Builder

	status := c.Response().StatusCode()
	_, _ = fmt.Fprintf(&sb, "%s -> %s %d %s %s", c.IP(), c.Method(), status, http.StatusText(status), c.Path())

	sep := "?"

	for key := range c.Request().URI().QueryArgs().All() {
		sb.WriteString(sep)
		sb.Write(key)
		sb.WriteString("=***")

		sep = "&"
	}

	sep = " { "

	for key, value := range c.Request().Header.All() {
		sb.WriteString(sep)
		sb.Write(key)
		sb.WriteByte(':')

		switch {
		case !slices.Contains(loggedHeaders, string(key)):
			sb.WriteString("***")
		case len(value) > 20:
			sb.Write(value[:12])
			sb.WriteString("...")
		default:
			sb.Write(value)
		}

		sep = ", "
	}

	if sep == ", " {
		sb.WriteString(" }")
	}

	return slog.StringValue(sb.String())
}
