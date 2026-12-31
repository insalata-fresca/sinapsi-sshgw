package sshgw

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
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
	{"upload", "Authorize one streamed write to a path that the server lists for uploads. Redeem the ticket on the data listener. Never pass file contents.", []argument{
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
		{"approvalId", "Approval to use for this command. Needs seq_index. Without a fitting approval nothing runs.", "string", false, true},
		{"seq_index", "Step of the approved batch, counted from 0. Needs approvalId.", "integer", false, true},
		{"authz", "", "object", false, true},
	}},
	{"read_file", "Read a remote file's contents and return the bytes to the caller (UTF-8, or base64 if binary). Path-bounded: secret files are refused.", []argument{
		{"connectionName", selectorRequired, "string", true, true},
		{"remotePath", "Absolute path to the remote file", "string", true, false},
		{"max_bytes", "Max bytes to return (capped at the server hard limit)", "integer", false, true},
		serverAlias,
	}},
	{"list-servers", "List the configured SSH servers reachable through the gateway.", nil},
	// Listed only with an approver.
	{proposeTool, "Request approval for an ordered batch of exact commands on one server. Nothing runs, neither now nor when the batch is approved. After the approval, call execute-command for each step in order with approvalId and seq_index.", []argument{
		{"commands", "Commands in execution order, exactly as execute-command will get them. Each must be a write.", "array", true, false},
		{"connectionName", selectorRequired, "string", false, true},
		serverAlias,
		{"ttl_seconds", "Seconds until the approval expires, 60 to 900. The default is 600.", "integer", false, true},
	}},
}

func catalog(publishing, writable, approving bool) []object {
	tools := make([]object, 0, len(toolDefinitions))
	for _, tool := range toolDefinitions {
		if tool.name == proposeTool && !approving {
			continue
		}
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
			if !approving && (arg.name == "approvalId" || arg.name == "seq_index") {
				continue
			}
			prop := object{"type": arg.kind}
			if arg.description != "" {
				prop["description"] = arg.description
			}
			if arg.kind == "array" {
				prop["items"], prop["minItems"], prop["maxItems"] = object{"type": "string"}, 1, approver.MaxSteps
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
		if tool.name == "upload" || tool.name == proposeTool {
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
	// arrived is when the request reached the gateway, before its body was read.
	arrived    time.Time
	callerHint string
	// identity is the caller that the trusted peer or the client token vouches
	// for, or empty.
	identity string
	text     map[string]*string
	number   map[string]*int
	commands []string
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
		case "array":
			var items []*string
			if json.Unmarshal(value, &items) != nil || items == nil || slices.Contains(items, nil) {
				return arguments{}, errBinding
			}
			for _, item := range items {
				a.commands = append(a.commands, *item)
			}
		case "object":
			// An unconfigured C# publisher is reflected in the schema, but
			// cannot be constructed from tool arguments. Keep injection internal.
			if !bytes.Equal(value, []byte("null")) {
				return arguments{}, errBinding
			}
		}
	}
	if (t.name == "upload" || t.name == proposeTool) && len(fields) > 0 {
		return arguments{}, errBinding
	}
	if t.name == "execute-command" {
		// Unknown arguments are ignored, but a misspelled approval would turn into a
		// call without one, and a standing permission could run it.
		for name := range fields {
			switch strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name)) {
			case "approvalid", "seqindex":
				return arguments{}, errBinding
			}
		}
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
