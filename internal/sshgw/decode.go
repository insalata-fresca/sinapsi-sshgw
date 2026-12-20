package sshgw

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

type jsonFields map[string]json.RawMessage

func isNull(raw json.RawMessage) bool { return bytes.Equal(raw, []byte("null")) }

func optionalString(value json.RawMessage) (string, error) {
	var text string
	if value == nil {
		return "", nil
	}
	err := json.Unmarshal(value, &text)
	return text, err
}

func (fields jsonFields) hasCaseVariant(name string) bool {
	for key := range fields {
		if key != name && strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

// exactFields preserves raw values and uses decoded key names, including escaped
// names. Unknown members are accepted unless they differ only by case from a
// recognized member.
func exactFields(raw []byte, known ...string) (jsonFields, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errArgumentShape
	}
	fields := make(jsonFields)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		if _, exists := fields[key]; exists {
			return nil, errArgumentShape
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errArgumentShape
	}
	for _, name := range known {
		if fields.hasCaseVariant(name) {
			return nil, errArgumentShape
		}
	}
	return fields, nil
}

// checkUniqueJSON walks nested objects, including content the tool ignores.
// Before calling it, validate string encoding and cap nesting depth.
func checkUniqueJSON(body []byte) error {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	return uniqueValue(d)
}

func uniqueValue(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		seen := make(map[string]struct{})
		for d.More() {
			name, err := d.Token()
			if err != nil {
				return err
			}
			key := name.(string)
			if _, exists := seen[key]; exists {
				return errArgumentShape
			}
			seen[key] = struct{}{}
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = d.Token()
	return err
}
