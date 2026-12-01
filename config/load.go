package config

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"

	"github.com/Sn0wo2/ordo"
	"github.com/Sn0wo2/ordo/format"
	"gopkg.in/yaml.v3"
)

var Loader = &ordo.Loader[Config]{
	Formats: []format.Format[Config]{
		format.NewFormatter[Config]("yaml", []string{".yml", ".yaml"}, 10, func(b []byte, v any) error {
			dec := yaml.NewDecoder(bytes.NewReader(b))
			dec.KnownFields(true)

			if err := dec.Decode(v); !errors.Is(err, io.EOF) {
				return err
			}

			return nil
		}, yaml.Marshal),
		format.JSON[Config](json.RejectUnknownMembers(true), jsontext.WithIndent("  ")),
	},
	Default:  &defaultConfig,
	Validate: (*Config).Validate,
}
