package reader

import (
	"encoding/json/v2"
	"fmt"

	"gopkg.in/yaml.v3"
)

type plain String

func (s *String) UnmarshalJSON(data []byte) error {
	var content string
	if json.Unmarshal(data, &content) == nil {
		*s = String{Content: content}

		return nil
	}

	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}

	return s.fromMap(m)
}

func (s *String) MarshalJSON() ([]byte, error) {
	if s.Type == "" || s.Type == StringTypeString {
		return json.Marshal(s.Content)
	}

	return json.Marshal((*plain)(s))
}

func (s *String) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*s = String{Content: node.Value}

		return nil
	}

	var m map[string]string
	if err := node.Decode(&m); err != nil {
		return err
	}

	return s.fromMap(m)
}

func (s *String) MarshalYAML() (any, error) {
	if s.Type == "" || s.Type == StringTypeString {
		return s.Content, nil
	}

	return (*plain)(s), nil
}

func (s *String) fromMap(m map[string]string) error {
	for k := range m {
		if k != "type" && k != "content" {
			return fmt.Errorf("unknown field %q in dynamic string", k)
		}
	}

	switch t := StringType(m["type"]); t {
	case "", StringTypeAuto, StringTypeString, StringTypePath, StringTypeHTTP:
		*s = String{Type: t, Content: m["content"]}

		return nil
	default:
		return fmt.Errorf("invalid dynamic string type: %q", t)
	}
}
