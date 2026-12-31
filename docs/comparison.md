# Comparing SSH gateways for MCP clients

Sinapsi SSH Gateway is a reference gateway for giving AI agents narrow SSH access that an operator can review. For a fixed decision table, server policy and request, the core makes a deterministic decision. Enforcement happens in the gateway, independently of the agent's prompt or cooperation. The [rule table](../rules/README.md), [core protocol](../spec/core-v4.md) and [conformance vectors](../conformance/v4/README.md) let a reviewer inspect and replay decisions.

For command writes and uploads, confirmed audit intent is a prerequisite to dispatch. Where approval is required, an independent service grants it and the gateway checks it again at execution. A missing remote result is reported as uncertain when the operation may have run. The [threat model](threat-model.md) describes the conditions and limits of these properties.

## xiongjiwei/mcp-ssh

This Go MCP server uses the system SSH client, `~/.ssh/config` and OpenSSH connection sharing via ControlMaster. Its approval providers are `auto_deny`, `auto_allow` and `webhook`. The execution handler submits the command string for approval and passes it to the session on success. That path has no command grammar parser. Audit entries go to a local log and optional VictoriaLogs delivery is asynchronous. The upstream README states MIT. [README](https://github.com/xiongjiwei/mcp-ssh/blob/e09ea43a1e14c7fc3d61ef4785b113b408df5ebf/README.md) · [Execution handler](https://github.com/xiongjiwei/mcp-ssh/blob/e09ea43a1e14c7fc3d61ef4785b113b408df5ebf/mcp/tools.go) · [SSH connector](https://github.com/xiongjiwei/mcp-ssh/blob/e09ea43a1e14c7fc3d61ef4785b113b408df5ebf/ssh/connector.go)

It fits existing OpenSSH setups that need persistent MCP sessions and a whole-command approval hook. For human operators whose primary need is an interactive terminal, a conventional SSH bastion is a better fit than a command-scoped MCP gateway.

## sv102/mcp-gate

MCP Gate is a Python web application packaged for Docker Compose under AGPL-3.0-or-later. It integrates SSH operations, agent and host administration, and approvals in one application. It uses host and agent command allowlists and deny lists, with regex validation for parameterized commands. Its browser UI provides TOTP for admin sign-in and WebSocket updates for approvals and audit. [README](https://github.com/sv102/mcp-gate/blob/c5a2583401abe9045f8062ad48eed202df261d5a/README.md) · [Dockerfile](https://github.com/sv102/mcp-gate/blob/c5a2583401abe9045f8062ad48eed202df261d5a/Dockerfile) · [Compose file](https://github.com/sv102/mcp-gate/blob/c5a2583401abe9045f8062ad48eed202df261d5a/compose.yaml) · [License](https://github.com/sv102/mcp-gate/blob/c5a2583401abe9045f8062ad48eed202df261d5a/LICENSE)

It fits operators who want a turnkey web console to manage hosts, agents, command sets and approvals together.

## Unguarded SSH MCP servers

A direct SSH wrapper that forwards arbitrary command strings relies on the remote account and any controls the operator puts around it. This can suit disposable environments or targets where server-side restrictions already define the full permitted command surface. If an agent can reach a general-purpose shell through such a wrapper, prompt instructions and client-side confirmations cannot enforce a server-side command policy.
