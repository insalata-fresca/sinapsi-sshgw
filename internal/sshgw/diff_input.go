package sshgw

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
)

type diffQuestion struct {
	Host      string `json:"host"`
	Op        string `json:"op"`
	Command   string `json:"command,omitempty"`
	Path      string `json:"path,omitempty"`
	Directory string `json:"directory"`
}

type diffForm struct {
	diffQuestion
	Count uint64 `json:"count"`
}

func (q diffQuestion) digest() [32]byte {
	body, _ := json.Marshal(q)
	return sha256.Sum256(body)
}

type diffEngine struct {
	Commit       string `json:"commit"`
	ConfigSHA256 string `json:"config_sha256"`
}

type diffBaseline struct {
	diffAnswer
	Engine diffEngine `json:"engine"`
}

type diffReplay struct {
	first diffBaseline
	count int
}

func loadDiffCorpus(path string) ([]diffForm, error) {
	var forms []diffForm
	indices := map[diffQuestion]int{}
	var total uint64
	err := readDiffLines(path, "corpus", func(line []byte) error {
		form, _, err := parseDiffLine(line, false)
		if err != nil {
			return err
		}
		if form.Count > math.MaxUint64-total {
			return errors.New("total count overflows uint64")
		}
		total += form.Count
		if index, ok := indices[form.diffQuestion]; ok {
			forms[index].Count += form.Count
		} else {
			indices[form.diffQuestion] = len(forms)
			forms = append(forms, form)
		}
		return nil
	})
	if err == nil && len(forms) == 0 {
		err = errors.New("corpus must contain at least one question")
	}
	return forms, err
}

func loadDiffReplay(path string) (map[[32]byte]diffReplay, error) {
	baselines := map[[32]byte]diffReplay{}
	err := readDiffLines(path, "old decisions", func(line []byte) error {
		form, old, err := parseDiffLine(line, true)
		if err != nil {
			return err
		}
		id := form.digest()
		entry := baselines[id]
		if entry.count == 0 {
			entry.first = old
		}
		entry.count++
		baselines[id] = entry
		return nil
	})
	return baselines, err
}

func readDiffLines(path, label string, visit func([]byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot open %s", label)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	// Accommodate JSON escapes for the full command and directory wire limits.
	s.Buffer(nil, 128<<10)
	line := 0
	for s.Scan() {
		line++
		if err := visit(s.Bytes()); err != nil {
			return fmt.Errorf("%s line %d: %w", label, line, err)
		}
	}
	if s.Err() != nil {
		return fmt.Errorf("cannot read %s line %d", label, line+1)
	}
	return nil
}

func parseDiffLine(line []byte, replay bool) (diffForm, diffBaseline, error) {
	form := diffForm{Count: 1}
	var old diffBaseline
	var engine json.RawMessage
	fields := map[string]any{
		"host": &form.Host, "op": &form.Op, "command": &form.Command,
		"path": &form.Path, "directory": &form.Directory, "count": &form.Count,
	}
	if replay {
		fields["decision"], fields["code"], fields["class"], fields["engine"] =
			&old.Decision, &old.Code, &old.Class, &engine
	}
	seen, err := diffObject(line, fields)
	if err != nil {
		return form, old, err
	}
	switch {
	case form.Host == "" || len(form.Host) > 1024 || strings.TrimSpace(form.Host) != form.Host ||
		strings.ContainsFunc(form.Host, unicode.IsControl):
		err = errors.New("invalid host")
	case form.Count == 0:
		err = errors.New("count must be positive")
	default:
		switch form.Op {
		case "decide":
			if !seen["command"] || seen["path"] {
				err = errors.New("decide requires command and accepts no path")
			}
		case "file", "upload":
			if !seen["path"] || seen["command"] {
				err = errors.New("file and upload require path and accept no command")
			}
			// These core operations have no directory field.
			if form.Directory != "" {
				err = errors.New("file and upload accept only an empty directory")
			}
		default:
			err = errors.New("op must be decide, file or upload")
		}
	}
	if err != nil || !replay {
		return form, old, err
	}
	if decisionIndex(old.Decision) < 0 || !diffCodeLabel(old.Code) ||
		seen["class"] && !diffClassLabel(old.Class) {
		return form, old, errors.New("invalid recorded decision, code or class")
	}
	_, err = diffObject(engine, map[string]any{
		"commit": &old.Engine.Commit, "config_sha256": &old.Engine.ConfigSHA256,
	})
	if err != nil || !isHex(old.Engine.Commit, 40) || !isHex(old.Engine.ConfigSHA256, 64) {
		return form, old, errors.New("engine requires commit and config_sha256 hex digests")
	}
	old.Engine.Commit = strings.ToLower(old.Engine.Commit)
	old.Engine.ConfigSHA256 = strings.ToLower(old.Engine.ConfigSHA256)
	return form, old, nil
}

// Avoid including JSON decoder errors or unrecognized keys in diagnostics:
// either can contain text supplied in the corpus.
func diffObject(raw []byte, fields map[string]any) (map[string]bool, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, errors.New("expected a JSON object")
	}
	seen := make(map[string]bool, len(fields))
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, errors.New("invalid JSON key")
		}
		key := token.(string)
		dest, ok := fields[key]
		if !ok {
			return nil, errors.New("unknown field")
		}
		if seen[key] {
			return nil, errors.New("duplicate field")
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return nil, fmt.Errorf("invalid %s", key)
		}
		if _, isString := dest.(*string); isString && !jsontext.ValidString(value) {
			return nil, fmt.Errorf("invalid %s", key)
		}
		if err := json.Unmarshal(value, dest); err != nil {
			return nil, fmt.Errorf("invalid %s", key)
		}
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return nil, errors.New("invalid JSON object")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("unexpected content after JSON object")
	}
	return seen, nil
}

func isHex(s string, size int) bool {
	_, err := hex.DecodeString(s)
	return len(s) == size && err == nil
}
