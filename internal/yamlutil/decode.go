package yamlutil

import (
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// Decode unmarshals YAML into target and rejects every key that no field accepts, naming the key by
// its dotted path.
func Decode(data []byte, target any) error {
	var document yaml.Node

	if err := yaml.Unmarshal(data, &document); err != nil {
		return err
	}

	if len(document.Content) > 0 {
		if err := checkKeys(document.Content[0], reflect.TypeOf(target), ""); err != nil {
			return err
		}
	}

	return yaml.Unmarshal(data, target)
}

func checkKeys(node *yaml.Node, typ reflect.Type, path string) error {
	if typ == nil {
		return nil
	}

	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	switch node.Kind {
	case yaml.MappingNode:
		return checkMappingKeys(node, typ, path)
	case yaml.SequenceNode:
		for _, item := range node.Content {
			if err := checkKeys(item, typ.Elem(), path); err != nil {
				return err
			}
		}
	}

	return nil
}

func checkMappingKeys(node *yaml.Node, typ reflect.Type, path string) error {
	switch typ.Kind() {
	case reflect.Struct:
		return checkStructKeys(node, typ, path)
	case reflect.Map:
		for i := 0; i+1 < len(node.Content); i += 2 {
			value := node.Content[i+1]
			if err := checkKeys(value, typ.Elem(), join(path, node.Content[i].Value)); err != nil {
				return err
			}
		}
	}

	return nil
}

func checkStructKeys(node *yaml.Node, typ reflect.Type, path string) error {
	fields := structFields(typ)

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value

		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown key %q", join(path, key))
		}

		if err := checkKeys(node.Content[i+1], field, join(path, key)); err != nil {
			return err
		}
	}

	return nil
}

func structFields(typ reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, typ.NumField())

	for i := range typ.NumField() {
		field := typ.Field(i)
		if field.PkgPath != "" {
			continue
		}

		name, ok := yamlFieldName(field)
		if !ok {
			continue
		}

		fields[name] = field.Type
	}

	return fields
}

func yamlFieldName(field reflect.StructField) (string, bool) {
	tag, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")

	switch {
	case tag == "-":
		return "", false
	case tag == "":
		return strings.ToLower(field.Name), true
	default:
		return tag, true
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}

	return path + "." + key
}
