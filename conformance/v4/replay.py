"""Encode the Protocol 4 fixtures and replay them against a core executable."""

import argparse
import json
import re
import struct
import subprocess
from pathlib import Path

MAX_FRAME = 262144
TABLE_ID = bytes(32)
OPERATIONS = {"table": 0x30, "decide": 0x31, "file": 0x32, "upload": 0x33, "parent": 0x34}
STATUS = {
    "OK": 0, "MALFORMED": 1, "UNKNOWN_OPCODE": 2, "LIMIT_EXCEEDED": 3,
    "BAD_TABLE": 4, "BAD_POLICY": 5, "BAD_SERVER": 6,
}
DECISION = {"DENY": 0, "APPROVAL": 1, "ALLOW": 2}
CLASS = {"READ": 0, "REVERSIBLE": 1, "IRREVERSIBLE": 2, "FORBIDDEN": 3, "UNKNOWN": 4, "SECRET": 5}
CODE = {
    "UNDERSTOOD": 0, "MISSING_VALUE": 7, "REPEATED_OPTION": 10, "BAD_ARGUMENT": 13,
    "SELECTOR_MISSING": 0x12, "NEEDS_OPTION": 0x16, "VALUES_DIFFER": 0x17, "EXCLUDED_OPTION": 0x18,
    "NET_REFUSED": 0x31, "DIRECTORY_REFUSED": 0x41, "SERVER_WORD": 0x42, "PATH_REFUSED": 0x44,
    "WRITE_NOT_LISTED": 0x47, "UPLOAD_REFUSED": 0x49, "PARENT_REFUSED": 0x4A, "RUNS_UNASKED": 0x4C,
}

NODE_FLAGS = (
    "DASHDASH", "INTERLEAVE", "WORD_STYLE", "STDIN", "SENDS", "RECURSES", "NEEDS_SELECTOR",
    "PIPE_STDIN", "BARE", "LITERAL", "DISK_CHECK",
)
OPTION_FLAGS = ("REPEATABLE", "SENDS", "RECURSES", "FOLLOWS", "SELECTOR", "FILLS_FIRST")
ARG_FLAGS = ("TARGET", "WRITE", "FOLDER", "DASH")
ARG_KINDS = ("", "PATH", "NUMBER", "WORD", "HOST", "URL", "TEXT", "PATTERN", "LISTED", "DISK", "RANGE")
POLICY_LISTS = (
    "protected", "safe", "globalDeny", "globalAllowOverride", "allow", "deny", "walk",
    "writable", "noWrite", "writeWalk", "noUpload", "unitDeny",
)


def byte_string(value):
    encoded = value.encode("utf-8")
    return struct.pack(">H", len(encoded)) + encoded


def array(values, encode=byte_string):
    return struct.pack(">H", len(values)) + b"".join(map(encode, values))


def flags(value, order, fmt="B"):
    return struct.pack(">" + fmt, sum(1 << order.index(name) for name in set(value)))


def encode_part(part):
    repeat = ("ONCE", "MAYBE", "ANY", "SOME").index(part["repeat"])
    return b"".join((
        bytes([repeat]), byte_string(part.get("lead", "")), array(part.get("words", [])),
        flags(part.get("class", []), ("LOWER", "UPPER", "DIGIT")), byte_string(part.get("chars", "")),
    ))


def encode_arg(arg):
    return b"".join((
        bytes([ARG_KINDS.index(arg["kind"])]), flags(arg.get("flags", []), ARG_FLAGS),
        array(arg.get("words", [])), array(arg.get("parts", []), encode_part),
        struct.pack(">BHBQ", ord(arg.get("keySep") or "\0"), arg.get("keyMax", 0),
                    ord(arg.get("rangeSep") or "\0"), arg.get("step", 0)),
    ))


def encode_option(option):
    mode = ("NONE", "ATTACHED", "SEPARATE", "EITHER", "OPTIONAL").index(option["mode"])
    return b"".join((
        byte_string(option["name"]), bytes([mode, option.get("effect", 0)]),
        flags(option.get("flags", []), OPTION_FLAGS), byte_string(option.get("needs", "")),
        array(option.get("plain", [])), byte_string(option.get("excludes", "")),
        encode_arg(option["arg"]) if mode else b"",
    ))


def encode_node(node):
    return b"".join((
        array(node["path"]), bytes([("LEAF", "GROUP").index(node["kind"]), node.get("effect", 0)]),
        flags(node.get("flags", []), NODE_FLAGS, "H"), struct.pack(">HH", node["min"], node["max"]),
        array(node["slots"], encode_arg), array(node["options"], encode_option),
    ))


def encode_table(table):
    return array(table.get("verbDirs", [])) + array(table["nodes"], encode_node)


def encode_policy(policy):
    return b"".join(array(policy.get(key, [])) for key in POLICY_LISTS)


def encode_run(run):
    return array(run["words"]) + bytes([run["effect"]]) + array(run["options"]) + array(run["args"])


def encode_server(server):
    return b"".join((
        array(server.get("words", [])), array(server.get("units", [])), array(server.get("roots", [])),
        bytes([server.get("only", False)]), array(server.get("writes", []), array),
        array(server.get("runs", []), encode_run), array(server.get("uploads", [])),
        array(server.get("disks", [])),
    ))


def encode_ticket(ticket):
    kind = ("", "COMMAND", "UPLOAD").index(ticket["kind"])
    return b"".join((
        bytes([kind]), byte_string(ticket["context"]), byte_string(ticket["directory"]),
        byte_string(ticket["text"]), struct.pack(">QB", ticket["expires"], ticket["used"]),
    ))


def request(fixtures, case):
    if "requestHex" in case:
        return bytes.fromhex(case["requestHex"])

    item = fixtures["defaults"] | case
    operation = item["operation"]
    body = bytes([OPERATIONS[operation]]) + TABLE_ID
    if operation in ("table", "decide"):
        body += encode_table(fixtures["tables"][item["table"]])
    if operation == "table":
        return body

    body += encode_policy(fixtures["policies"][item["policy"]])
    body += encode_server(fixtures["servers"][item["server"]])
    if operation in ("decide", "upload"):
        body += byte_string(item["context"]) + struct.pack(">Q", item["now"])
        body += array(item["tickets"], encode_ticket)
    if operation == "decide":
        return body + byte_string(item["directory"]) + byte_string(item["command"])
    if operation == "file":
        return body + byte_string(item["path"])
    if operation == "upload":
        return body + byte_string(item["path"]) + byte_string(item.get("content", ""))
    return body + byte_string(item["file"]) + byte_string(item["parent"])


def encode_check(check):
    if check[0] == "DISK":
        _, path = check
        return b"\x01" + byte_string(path)
    kind, path, folder = check
    if kind != "FILE_PARENT":
        raise ValueError(f"unknown check kind {kind}")
    return b"\x00" + byte_string(path) + bytes([folder])


def expected(case):
    expect = case["expect"]
    status = STATUS[expect["status"]]
    if status:
        return bytes([status])
    if "hello" in expect:
        return None
    prefix = b"\x00" + TABLE_ID
    if "nodes" in expect:
        return prefix + struct.pack(">H", expect["nodes"])
    decision, classification, code, detail, stage, word, ticket, *checks = expect["answer"]
    body = prefix + struct.pack(">BBBBHHH", DECISION[decision], CLASS[classification], CODE[code],
                                detail, stage, word, ticket)
    if checks:
        return body + array(checks[0], encode_check)
    if "canonical" in expect:
        return body + byte_string(expect["canonical"])
    return body


def match_hello(response, wanted):
    match = re.fullmatch(
        rb"\x00(..)(\x00.)([A-Za-z0-9._+-]{1,64})(\x00.)([A-Za-z0-9._+-]{1,64})"
        rb"\x00{32}(....)(..)(.*)", response, re.DOTALL,
    )
    if match is None:
        return False
    protocol, name_length, name, version_length, version, maximum, op_count, ops = match.groups()
    protocol, name_length, version_length, maximum, op_count = (
        int.from_bytes(field, "big") for field in (protocol, name_length, version_length, maximum, op_count)
    )
    return (
        (len(name), len(version), len(ops)) == (name_length, version_length, op_count)
        and [protocol, maximum, list(ops)] == wanted
    )


def frame(body):
    if not 1 <= len(body) <= MAX_FRAME:
        raise ValueError("invalid body size")
    return struct.pack(">I", len(body)) + body


def responses(stream):
    while stream:
        if len(stream) < 4:
            raise ValueError("incomplete response length")
        size = struct.unpack_from(">I", stream)[0]
        if not 1 <= size <= MAX_FRAME or len(stream) < 4 + size:
            raise ValueError("invalid response body size")
        yield stream[4:4 + size]
        stream = stream[4 + size:]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--core", type=Path, help="compare the framed responses of this executable")
    mode.add_argument("--emit", action="store_true", help="print request and response bodies as JSON lines")
    args = parser.parse_args()
    fixtures = json.loads(Path(__file__).with_name("vectors.json").read_text())
    cases = fixtures["vectors"]
    if len({case["id"] for case in cases}) != len(cases):
        raise ValueError("duplicate vector ID")
    encoded = [(request(fixtures, case), expected(case)) for case in cases]
    frames = b"".join(frame(body) for body, _ in encoded)

    if args.emit:
        for case, (body, answer) in zip(cases, encoded, strict=True):
            line = {"id": case["id"], "requestHex": body.hex()}
            if answer is None:
                line["hello"] = case["expect"]["hello"]
            else:
                line["responseHex"] = answer.hex()
            print(json.dumps(line))
    elif args.core:
        process = subprocess.run(
            [str(args.core.resolve(strict=True))], input=frames, capture_output=True,
            cwd="/", env={}, timeout=60, check=True,
        )
        for case, (_, answer), response in zip(cases, encoded, responses(process.stdout), strict=True):
            matches = (
                response == answer if answer is not None else match_hello(response, case["expect"]["hello"])
            )
            if not matches:
                want = answer.hex() if answer is not None else case["expect"]["hello"]
                raise SystemExit(f"{case['id']}: expected {want}, received {response.hex()}")
        print(f"{len(cases)} Protocol 4 responses matched")
    else:
        print(f"{len(cases)} Protocol 4 fixture requests and expectations encoded")


if __name__ == "__main__":
    main()
