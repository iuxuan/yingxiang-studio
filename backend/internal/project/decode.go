package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
)

// Required fields cannot silently become zero values when JSON omits them or sends null.
func decodeDraft(data []byte) (Draft, error) {
	var draft Draft
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&draft); err != nil {
		return draft, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return draft, errors.New("multiple values")
	}
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return draft, err
	}
	if !hasShape(raw, reflect.TypeOf(draft)) {
		return draft, errors.New("missing or null field")
	}
	return draft, nil
}
func hasShape(value any, kind reflect.Type) bool {
	if kind.Kind() == reflect.Pointer {
		return value == nil || hasShape(value, kind.Elem())
	}
	if value == nil {
		return false
	}
	switch kind.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		allowed := map[string]bool{}
		for i := 0; i < kind.NumField(); i++ {
			allowed[strings.Split(kind.Field(i).Tag.Get("json"), ",")[0]] = true
		}
		for key := range object {
			if !allowed[key] {
				return false
			}
		}
		for i := 0; i < kind.NumField(); i++ {
			field := kind.Field(i)
			tag := field.Tag.Get("json")
			name := strings.Split(tag, ",")[0]
			child, exists := object[name]
			if !exists {
				if strings.Contains(tag, ",omitempty") {
					continue
				}
				return false
			}
			// Optional character details are omitted, not null (same as the TS validator).
			if child == nil && strings.Contains(tag, ",omitempty") {
				return false
			}
			if !hasShape(child, field.Type) {
				return false
			}
		}
	case reflect.Slice:
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			if !hasShape(item, kind.Elem()) {
				return false
			}
		}
	}
	return true
}
