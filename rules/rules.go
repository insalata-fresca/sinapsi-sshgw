// Package rules embeds and validates the policy shared by decision cores.
package rules

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

//go:embed rules.json
var data []byte
var Digest = sha256.Sum256(data)
var Checksum = hex.EncodeToString(Digest[:])

// Validate the bytes before any engine can compile a table from them.
var Default = func() File {
	f, err := Load(data)
	if err != nil {
		panic(fmt.Errorf("embedded rules: %w", err))
	}
	return f
}()

func Names(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func (r *Row) UnmarshalJSON(raw []byte) error {
	if raw[0] == '"' {
		return json.Unmarshal(raw, &r.Name)
	}
	type row Row
	return json.Unmarshal(raw, (*row)(r))
}

// Check exact keys before encoding/json can fold case or replace duplicates.
// Named maps admit new entries. Struct fields describe the closed vocabulary.
func shape(dec *json.Decoder, typ reflect.Type) error {
	start := dec.InputOffset()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return errors.New("null rule")
	}
	switch tok {
	case json.Delim('{'):
		if typ.Kind() != reflect.Struct && typ.Kind() != reflect.Map {
			return errors.New("unexpected object")
		}
		seen := map[string]bool{}
		fields := map[string]reflect.Type{}
		if typ.Kind() == reflect.Struct {
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				fields[tag] = f.Type
			}
		}
		for dec.More() {
			key, e := dec.Token()
			if e != nil {
				return e
			}
			k, ok := key.(string)
			if !ok || k == "" || strings.TrimSpace(k) != k || seen[k] {
				return errors.New("empty, untrimmed or duplicate key")
			}
			seen[k] = true
			child := fields[k]
			if typ.Kind() == reflect.Map {
				child = typ.Elem()
			}
			if child == nil {
				return fmt.Errorf("unknown field %q", k)
			}
			if err := shape(dec, child); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
		if typ == reflect.TypeFor[File]() && len(seen) != len(fields) {
			return errors.New("missing rule section")
		}
		if len(seen) == 0 && typ != reflect.TypeFor[Options]() {
			return errors.New("empty object")
		}
		_, err = dec.Token()
	case json.Delim('['):
		if typ.Kind() != reflect.Slice || !dec.More() {
			return errors.New("unexpected or empty list")
		}
		for dec.More() {
			if err := shape(dec, typ.Elem()); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	default:
		if s, ok := tok.(string); ok && strings.TrimSpace(s) == "" {
			return fmt.Errorf("empty name at byte %d", start)
		}
	}
	return err
}

func Load(raw []byte) (File, error) {
	var f File
	if !utf8.Valid(raw) || !json.Valid(raw) {
		return File{}, errors.New("invalid rule file")
	}
	// Preserve the distinction between invalid escapes and a literal replacement character.
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		start := i
		i++
		for raw[i] != '"' {
			if raw[i] == '\\' {
				i++
			}
			i++
		}
		if !jsontext.ValidString(raw[start : i+1]) {
			return File{}, errors.New("invalid Unicode string")
		}
	}
	if err := shape(json.NewDecoder(bytes.NewReader(raw)), reflect.TypeFor[File]()); err != nil {
		return File{}, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return File{}, err
	}
	if f.Format != "sshgw" || f.Version != 1 || len(f.EngineShort) != 1 {
		return File{}, errors.New("unsupported format or version")
	}
	if err := validate(reflect.ValueOf(f)); err != nil {
		return File{}, err
	}
	lists := protocol.Lists{Protected: Names(f.ProtectedPaths), Safe: Names(f.SafeDevPaths), GlobalDeny: Names(f.GlobalDeny), GlobalAllowOverride: Names(f.GlobalAllowOverride)}
	if _, err := protocol.PathsRequest("/", lists); err != nil {
		return File{}, err
	}
	for _, s := range lists.Safe {
		if strings.IndexFunc(s, func(r rune) bool { return r < 32 || r > 126 || r >= 'A' && r <= 'Z' }) >= 0 {
			return File{}, errors.New("invalid safe device")
		}
	}
	return f, nil
}

// Full option spellings include a dash. Grammars store the letters or
// the name after the dashes and are validated separately.
func checkOptions(lists ...[]Row) error {
	for _, rows := range lists {
		for _, row := range rows {
			if !strings.HasPrefix(row.Name, "-") {
				return errors.New("option must start with a dash")
			}
		}
	}
	return nil
}

func validate(v reflect.Value) error {
	switch x := v.Interface().(type) {
	case Row:
		if x.Name == "" || strings.TrimSpace(x.Name) != x.Name || x.Origin != "" && x.Origin != "example" {
			return errors.New("invalid name or origin")
		}
		return nil
	case File:
		for _, row := range x.MutatingVerbs {
			if _, found := x.ReadVerbs[row.Name]; found {
				return errors.New("verb is both read and mutating")
			}
		}
		for _, rows := range [][]Row{x.WriteRoots, x.ShallowWriteRoots} {
			for _, row := range rows {
				if len(row.Name) < 3 || !strings.HasPrefix(row.Name, "/") || !strings.HasSuffix(row.Name, "/") {
					return errors.New("write roots must start and end with a slash and name a directory")
				}
			}
		}
		for _, table := range []map[string][]Row{x.ClientValues, x.OutputFormatOptions} {
			for _, rows := range table {
				if err := checkOptions(rows); err != nil {
					return err
				}
			}
		}
		if err := checkOptions(
			x.CurlFileFlags, x.CurlUnsafeOptions, x.DateValueOptions, x.DockerComposeConfigUnsafe, x.FileUnsafeOptions,
			x.GitBranchListFlags, x.GitBranchUnsafe, x.GitConfigReadModes, x.GitConfigReadOptions, x.GitDiffSummary,
			x.GitPatchFlags, x.GitTagListFlags, x.GitTagUnsafe, x.GitUnsafeOptions, x.GrepValueLongOptions, x.HostnameReadOptions,
			x.LsValueLongOptions, x.NatsSubUnsafe, x.NatsUnsafe, x.NetcatUnsafeOptions, x.PsValued, x.RgUnsafeOptions,
			x.RgValueLongOptions, x.TreeValueOptions, x.WgetReadSwitches, x.WgetReadValues, x.GitObjectFlags, x.GitDeleteFlags, x.RemoveFlags,
		); err != nil {
			return err
		}
	case Options:
		if err := checkOptions(x.Switches, x.Values); err != nil {
			return err
		}
	case Verb:
		if err := checkOptions(x.WriteFlags); err != nil {
			return err
		}
		switch x.Kind {
		case "leaf":
			if x.Read != nil || x.Mutating != nil {
				return errors.New("subcommands on leaf")
			}
		case "subcommands":
			if len(x.Read) == 0 || x.WriteFlags != nil {
				return errors.New("invalid subcommand table")
			}
		default:
			return errors.New("unknown verb kind")
		}
	case Refusal:
		if err := checkOptions(x.Long, x.Safe); err != nil {
			return err
		}
		if x.Short == "" && len(x.Long) == 0 {
			return errors.New("empty refusal")
		}
	case Grammar:
		if x.Switches+x.Values+x.Attached == "" && len(x.Long)+len(x.Valued) == 0 {
			return errors.New("empty grammar")
		}
	}
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if err := validate(v.Field(i)); err != nil {
				return fmt.Errorf("%s: %w", v.Type().Field(i).Name, err)
			}
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			if err := validate(it.Value()); err != nil {
				return err
			}
		}
	case reflect.Slice:
		seen := map[string]bool{}
		for i := 0; i < v.Len(); i++ {
			row := v.Index(i)
			if err := validate(row); err != nil {
				return err
			}
			name := row.Interface().(Row).Name
			if seen[name] {
				return errors.New("duplicate name")
			}
			seen[name] = true
		}
	}
	return nil
}
