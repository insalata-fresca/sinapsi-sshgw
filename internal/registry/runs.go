package registry

import (
	"encoding/json"
	"fmt"
)

type WriteRun struct {
	Command string   `json:"command"`
	Effect  byte     `json:"effect"`
	Options []string `json:"options"`
	Args    []string `json:"args"`
}

func parseRuns(raw json.RawMessage) ([]WriteRun, error) {
	entries, err := decodeRequired[[]json.RawMessage](raw)
	if err != nil {
		return nil, err
	}
	runs := make([]WriteRun, len(entries))
	for i, item := range entries {
		r := &runs[i]
		fields := 0
		err := decodeObject(item, func(name string, value json.RawMessage) error {
			fields++
			switch name {
			case "command":
				return decodeString(value, &r.Command)
			case "effect":
				effect, err := decodeRequired[byte](value)
				r.Effect = effect
				return err
			case "options", "args":
				list, err := parseStringList(value)
				if err != nil || list == nil {
					return fmt.Errorf("expected an array of strings")
				}
				if name == "options" {
					r.Options = list
				} else {
					r.Args = list
				}
				return nil
			default:
				return fmt.Errorf("unknown field")
			}
		})
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", i, err)
		}
		if fields != 4 {
			return nil, fmt.Errorf("entry %d needs command, effect, options and args", i)
		}
	}
	return runs, nil
}
