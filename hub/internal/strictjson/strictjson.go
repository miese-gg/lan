// Package strictjson decodes JSON more strictly than encoding/json, which accepts duplicate
// keys, matches field names without regard to case, and repairs invalid UTF-8.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"unicode/utf8"
)

var (
	ErrInvalid      = errors.New("invalid JSON")
	ErrDuplicateKey = errors.New("duplicate JSON key")
)

const (
	maxDepth = 64
	// MaxInteger is the largest integer that every JSON implementation represents exactly.
	MaxInteger = 1<<53 - 1
)

// Decode returns objects as map[string]any, lists as []any, and numbers as json.Number.
func Decode(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeValue(decoder, 0)
	if errors.Is(err, ErrDuplicateKey) {
		return nil, err
	}
	if err != nil {
		return nil, ErrInvalid
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrInvalid
	}
	return value, nil
}

func decodeValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, ErrInvalid
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := map[string]any{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, ErrInvalid
			}
			if _, exists := object[name]; exists {
				return nil, ErrDuplicateKey
			}
			if object[name], err = decodeValue(decoder, depth+1); err != nil {
				return nil, err
			}
		}
		_, err := decoder.Token()
		return object, err
	case json.Delim('['):
		list := []any{}
		for decoder.More() {
			item, err := decodeValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, item)
		}
		_, err := decoder.Token()
		return list, err
	}
	return token, nil
}

// Object decodes an object that has all required fields and no others except the optional ones.
func Object(data []byte, required, optional []string) (map[string]any, error) {
	value, err := Decode(data)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, ErrInvalid
	}
	for _, name := range required {
		if _, exists := object[name]; !exists {
			return nil, ErrInvalid
		}
	}
	for name := range object {
		if !slices.Contains(required, name) && !slices.Contains(optional, name) {
			return nil, ErrInvalid
		}
	}
	return object, nil
}

// Integer returns a non-negative integer written without sign, fraction, or exponent.
func Integer(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	result, err := strconv.ParseUint(number.String(), 10, 63)
	return int64(result), err == nil && result <= MaxInteger
}
