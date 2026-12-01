//go:build ignore

package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"

	"github.com/Sn0wo2/CatSync/config"
	"github.com/Sn0wo2/CatSync/config/reader"
	"github.com/invopop/jsonschema"
	orderedmap "github.com/pb33f/ordered-map/v2"
)

func main() {
	output := flag.String("o", "config.schema.json", "output schema file path")
	flag.Parse()

	reflector := jsonschema.Reflector{
		Mapper: func(t reflect.Type) *jsonschema.Schema {
			switch t {
			case reflect.TypeFor[config.ActionType]():
				return &jsonschema.Schema{Type: "string", Enum: []any{config.ActionFile, config.ActionString, config.ActionServer, config.ActionReload}}
			case reflect.TypeFor[config.AuthFallbackType]():
				return &jsonschema.Schema{Type: "string", Enum: []any{config.AuthFallbackNext, config.AuthFallbackJump}}
			case reflect.TypeFor[reader.String]():
				properties := orderedmap.New[string, *jsonschema.Schema]()
				properties.Set("type", &jsonschema.Schema{
					Type: "string",
					Enum: []any{reader.StringTypeAuto, reader.StringTypeString, reader.StringTypePath, reader.StringTypeHTTP},
				})
				properties.Set("content", &jsonschema.Schema{Type: "string"})

				return &jsonschema.Schema{
					OneOf: []*jsonschema.Schema{
						{Type: "string"},
						{Type: "object", Properties: properties, AdditionalProperties: jsonschema.FalseSchema, Required: []string{"content"}},
						{Type: "null"},
					},
				}
			}

			return nil
		},
	}

	schema := reflector.Reflect(&config.Config{})
	schema.Title = "CatSync Config"
	schema.Description = "Configuration schema for CatSync HTTP server"

	has := func(key string, s *jsonschema.Schema) *jsonschema.Schema {
		properties := orderedmap.New[string, *jsonschema.Schema]()
		properties.Set(key, s)

		return &jsonschema.Schema{Required: []string{key}, Properties: properties}
	}

	action := schema.Definitions["Action"]

	for _, t := range []config.ActionType{config.ActionFile, config.ActionString, config.ActionServer, config.ActionReload} {
		typeIs := has("type", &jsonschema.Schema{Const: t})

		action.AllOf = append(action.AllOf, &jsonschema.Schema{If: &jsonschema.Schema{Required: []string{string(t)}}, Then: typeIs})

		if t == config.ActionFile || t == config.ActionServer {
			action.AllOf = append(action.AllOf, &jsonschema.Schema{If: typeIs, Then: &jsonschema.Schema{Required: []string{string(t)}}})
		}
	}

	nonEmpty := &jsonschema.Schema{Type: "string", MinLength: new(uint64(1))}

	status := schema.Definitions["ActionModifierStatus"]
	status.AnyOf = []*jsonschema.Schema{has("status", &jsonschema.Schema{Minimum: "100"}), has("upstream", nonEmpty)}
	status.Properties.Value("status").AnyOf = []*jsonschema.Schema{{Const: 0}, {Minimum: "100", Maximum: "599"}}

	for def, field := range map[string]string{"Server": "address", "ActionFileData": "path", "ActionServerData": "directory", "ActionModifierVersion": "placeholder"} {
		schema.Definitions[def].Properties.Value(field).MinLength = nonEmpty.MinLength
	}

	schema.Definitions["ServerTLS"].AllOf = []*jsonschema.Schema{
		{If: has("cert", nonEmpty), Then: has("key", nonEmpty)},
		{If: has("key", nonEmpty), Then: has("cert", nonEmpty)},
	}

	data, err := json.Marshal(schema, jsontext.WithIndent("  "))
	if err != nil {
		log.Fatalf("Error marshaling schema: %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(*output), 0o750); err != nil {
		log.Fatalf("Error creating directory: %v", err)
	}

	if err := os.WriteFile(*output, data, 0o666); err != nil {
		log.Fatalf("Error writing file: %v", err)
	}

	fmt.Printf("Generated %s\n", *output)
}
