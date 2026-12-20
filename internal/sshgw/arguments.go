package sshgw

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
)

type argument struct {
	name, description, kind string
	required, nullable      bool
}

type toolDefinition struct {
	name, description string
	args              []argument
}

const selectorDefault = "Server name from list-servers. The wire contract is 'connectionName'; 'server' is accepted as an alias. connectionName wins when both are given; when both are absent this defaults to the 'default' server."
const selectorRequired = "Server name from list-servers. The wire contract is 'connectionName'; 'server' is accepted as an alias. connectionName wins when both are given; one of the two is REQUIRED."

var serverAlias = argument{"server", "Alias for connectionName (the harness may send the selector under this name). connectionName wins when both are given.", "string", false, true}
var toolDefinitions = []toolDefinition{
	{"upload", "Authorize one streamed write after operator approval. Redeem the ticket on the data listener. Never pass file contents.", []argument{
		{"size", "Exact byte count", "integer", true, false},
		{"sha256", "Lowercase SHA-256 hex digest", "string", true, false},
		{"opencloudUrl", "Optional short-lived OpenCloud HTTPS download URL. Redeem with an empty body.", "string", false, true},
		{"remotePath", "Remote destination path", "string", true, false},
		{"connectionName", selectorDefault, "string", false, true},
		serverAlias,
	}},
	{"execute-command", "Run a (read-only, capability-authorized) command on a configured server and return its output.", []argument{
		{"cmdString", "Command to execute (must authorize as a read under the server's capability model). The wire contract is 'cmdString'; 'command' and 'cmd' are accepted as aliases.", "string", false, true},
		{"connectionName", selectorDefault, "string", false, true},
		serverAlias,
		{"command", "Alias for cmdString. cmdString wins when both are given.", "string", false, true},
		{"cmd", "Alias for cmdString. cmdString and command both win over this.", "string", false, true},
		{"directory", "Optional absolute working directory to run the command in (no shell metacharacters)", "string", false, true},
		{"timeout", "Optional per-call timeout in ms (clamped to the server hard cap)", "integer", false, true},
		{"authz", "", "object", false, true},
	}},
	{"read_file", "Read a remote file's contents and return the bytes to the caller (UTF-8, or base64 if binary). Path-bounded: secret files are refused.", []argument{
		{"connectionName", selectorRequired, "string", true, true},
		{"remotePath", "Absolute path to the remote file", "string", true, false},
		{"max_bytes", "Max bytes to return (capped at the server hard limit)", "integer", false, true},
		serverAlias,
	}},
	{"list-servers", "List the configured SSH servers reachable through the gateway.", nil},
}

func catalog(publishing, writable bool) []object {
	tools := make([]object, 0, len(toolDefinitions))
	for _, tool := range toolDefinitions {
		if writable && tool.name == "execute-command" {
			tool.description = "Run an authorized command. Check list-servers for read-only targets. Writes require a supported operation and audit admission."
		}
		properties := object{}
		var required []string
		for _, arg := range tool.args {
			if writable && arg.name == "cmdString" {
				arg.description = "Command to execute under the server policy. Aliases: command, cmd."
			}
			if arg.name == "authz" && publishing {
				continue
			}
			prop := object{"type": arg.kind}
			if arg.description != "" {
				prop["description"] = arg.description
			}
			if arg.nullable {
				prop["type"] = []string{arg.kind, "null"}
			}
			if arg.required {
				required = append(required, arg.name)
			} else {
				prop["default"] = nil
			}
			properties[arg.name] = prop
		}
		schema := object{"type": "object", "properties": properties}
		if tool.name == "upload" {
			schema["additionalProperties"] = false
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		definition := object{"name": tool.name, "description": tool.description, "inputSchema": schema}
		if tool.name != "list-servers" {
			definition["execution"] = object{"taskSupport": "optional"}
		}
		tools = append(tools, definition)
	}
	return tools
}

type arguments struct {
	callerHint string
	text       map[string]*string
	number     map[string]*int
}

var errArgumentShape = errors.New("invalid tool arguments")
var errBinding = errors.New("tool argument binding failed")

func (t toolDefinition) bind(raw json.RawMessage) (arguments, error) {
	var fields jsonFields
	if raw != nil && !isNull(raw) {
		var err error
		fields, err = exactFields(raw)
		if err != nil {
			return arguments{}, err
		}
	}
	a := arguments{text: make(map[string]*string), number: make(map[string]*int)}
	for _, arg := range t.args {
		if fields.hasCaseVariant(arg.name) {
			return arguments{}, errArgumentShape
		}
		value, exists := fields[arg.name]
		if arg.required && !exists {
			return arguments{}, errBinding
		}
		if !exists {
			continue
		}
		delete(fields, arg.name)
		switch arg.kind {
		case "string":
			var text *string
			if err := json.Unmarshal(value, &text); err != nil {
				return arguments{}, errBinding
			}
			a.text[arg.name] = text
		case "integer":
			number, err := nullableInt32(value)
			if err != nil {
				return arguments{}, errBinding
			}
			a.number[arg.name] = number
		case "object":
			// An unconfigured C# publisher is reflected in the schema, but
			// cannot be constructed from tool arguments. Keep injection internal.
			if !bytes.Equal(value, []byte("null")) {
				return arguments{}, errBinding
			}
		}
	}
	if t.name == "upload" && len(fields) > 0 {
		return arguments{}, errBinding
	}
	return a, nil
}

// validJSONStrings checks depth and strings in parsed JSON without normalizing
// duplicate keys, escaped property names or surrogate pairs.
func validJSONStrings(raw []byte) bool {
	depth := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '{', '[':
			depth++
			if depth > 64 {
				return false
			}
			continue
		case '}', ']':
			depth--
			continue
		case '"':
		default:
			continue
		}
		start := i
		for i++; i < len(raw) && raw[i] != '"'; i++ {
			if raw[i] == '\\' {
				i++
			}
		}
		if i == len(raw) || !jsontext.ValidString(raw[start:i+1]) {
			return false
		}
	}
	return true
}
