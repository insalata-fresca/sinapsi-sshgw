# Decision core, protocol 4

This specification extends [protocol 3](core-v3.md). Section numbers below
refer to that specification. Apply its rules with the replacements and
additions on this page. Use the [protocol 4 vectors](../conformance/v4/vectors.json)
for both cores. The current protocol 3 table, operations and vectors retain
their protocol 3 meanings.

## Sections 2 and 5. Disk words in the net

The net still examines the same candidates, counts them the same way and
skips word 0. If candidate 0 would be refused, defer that refusal only when
the **whole word** equals an entry of the current server's `disks` list,
byte for byte. Judge every other candidate as usual. A suffix of a word,
including an attached option value, cannot be deferred.

Run the net before reading, as in §9.1. Its immediate refusals take
precedence over parsing. After a successful reading of §§7.1–7.4 and
before §7.5, each deferred word must be bound to an unkeyed `DISK` argument
with offset zero at that word index. The first deferred word that is not
so bound gives `NET_REFUSED` (class `SECRET`). Bindings of the same string
at another word index do not count. An incomplete reading already refuses
the stage with its reading error. No incomplete reading can clear a
deferred refusal and become possible.

`DISK` is a command argument kind. It gives no exception to the directory,
file, parent, upload, `PATH` or server-word rules, and adds nothing to
`policy.safe`. A zero-length `disks` list has the protocol 3 net behavior.

## Sections 6 and 7. Table and reading

### A. Equal keys

An argument can specify a nonzero `keySep` and optional `keyMax`. Split
its value at the first `keySep`; it must occur and the bytes before it
(the **key**) must be nonempty. If `keyMax` is nonzero, the key must be a
canonical positive ASCII decimal integer at most `keyMax`. Canonical means
digits only, first digit 1 through 9. Check the suffix with the argument
kind's existing `IN` rule. Missing separators, invalid keys and rejected
suffixes give the usual `BAD_ARGUMENT` at the value word. Keep the full
value as the argument value for all other rules, including `runs.args`.

In §7.6, after the effect, selector, sending and walk checks, visit the
keys of the stage's arguments in word order. Compare each to the first
key, byte for byte. At the first different key give `VALUES_DIFFER`
(`0x17`, `FORBIDDEN`) at the word that holds that value. Zero or one key
passes. The comparison covers the entire stage, including options of
earlier nodes and any marked operands. Each stage starts with no keys.

### B. Disk from the server list

`IN(v, DISK, node)` holds only if `v` byte-for-byte equals an entry in
`server.disks` and its argument starts at byte zero of its word. A disk
can be an operand or a separate option value. It is neither a `PATH`
argument nor a file upload target. No folding, cleaning, pattern
matching, or symlink resolution takes place in the core.

Add the optional server list `disks` (default empty). Each entry must
have the prefix `/dev/disk/by-id/` followed by one nonempty component
of bytes `0x21..0x7E`. The component must not be `.` or `..`, contain
`/` or the glob metacharacters `*?[]`, or end in `-part[0-9]+`.
Otherwise give `BAD_SERVER`. Kernel names and relative paths fail
the prefix test.

The server operator vouches that each entry resolves to a whole disk
on that server and maintains those aliases under trusted control. The
core checks their spelling and membership.

### C. Stepped range

Add the `RANGE` kind. Its text consists of two canonical positive
ASCII decimal integers of 1 to 15 digits separated by exactly one
`rangeSep` byte. Its parameters are `rangeSep` and a positive `step`.
The first integer must be divisible by `step`, and the second must be
strictly greater than the first. This rule also works as the suffix of
a keyed argument, with the same or a different separator. No zero,
leading zero, sign, unit suffix, relative offset or default value fits.
An unsuccessful test gives the usual `BAD_ARGUMENT`.

### Options and rows

Add an optional `excludes` option name. After checking all `needs` in
§7.5, check the used options. If a used option names an excluded option
and both are used on the same node, give `EXCLUDED_OPTION` (`0x18`,
`UNKNOWN`, no word). The order in which the two are used is immaterial.
One declaration suffices. `plain` excuses only a missing `needs` partner.

Add the node flag `DISK_CHECK`, written `disk-check` in a rule file.
It applies on a leaf when the stage has effect 1 or 2. §8.4 emits a disk
check for its sole disk operand. A read on that leaf emits no disk check.

Add these §6.3 rules for `BAD_TABLE`:

- A nonempty `excludes` must name another option on the same node.
- A separator is one of the printable ASCII punctuation bytes
  `0x21..0x2F`, `0x3A..0x40`, `0x5B..0x60` or `0x7B..0x7E`.
  Zero `keySep` requires zero `keyMax`. A nonzero `keySep` is allowed
  only on `NUMBER`, `WORD`, `TEXT`, `PATTERN` or `RANGE`.
- `RANGE` requires a separator and `1 <= step <= 999999999999999`.
  Every other kind requires zero `rangeSep` and zero `step`.
- `DISK_CHECK` must be on a leaf with `min = max = 1` and exactly one
  slot of kind `DISK`. No restart of the net or fallback to another
  argument kind occurs when a check fails.

The §6.3 restrictions on `words`, `parts` and path flags still apply.

### Rule-file form

The new forms in [the rule-file format](table-format.md) are
`disk` and `range(SEP STEP)` arguments, an optional `key(SEP [MAX])`
after an argument and before any `dash`, `excludes(NAME)` on an option,
and `disk-check` on a leaf. `SEP` is a one-byte token; quote punctuation
as needed. `STEP` and optional `MAX` are canonical positive decimals
(`MAX` fits a `u16`). Absence of `MAX` means zero on the wire. A
rule-file example that needs a disk supplies a synthetic server list
when run through the core. That list holds only
`/dev/disk/by-id/example-disk-a`.

The partition row used by the vectors is the following. It describes
the accepted shell words. It does not authorize a write by itself.

```text
row sgdisk : leaf 1-1 needs-selector disk-check
  slot disk
  opt --print none selector excludes(--delete)
  opt --delete attached pattern(once(chars(123456789)) maybe(0-9) maybe(0-9)) selector effect=2 excludes(--new)
  opt --new attached range(":" 2048) key(":" 999) selector effect=2 needs(--typecode) excludes(--print)
  opt --typecode attached word(BF01 EF00 EF02) key(":" 999) needs(--new)
```

`--print` reads. `--delete=N` and the pair
`--new=N:START:END --typecode=N:TYPE` are irreversible writes. Exactly
one operation is selected per invocation. Both creation options are
required and each option can appear only once. N is 1 through 999,
START and END are inclusive, and the approved START is a positive
multiple of 2048. This excludes the `sgdisk` zero sentinel and its
implicit alignment or sizing decisions.

## Sections 8.4 and 11.6. Checks and the gateway

For a possible command, report the file checks of §8.4 and each applicable
disk check together in argument word order. A file check carries the path
and folder flag. A disk check carries the exact disk operand. All checks
belong to the one writing stage. On `DENY` the list is empty.

The gateway performs the [disk check](sgdisk-output.md) on the same
connection that will run the write, after storing the intent and before
spending a ticket or starting the write. It applies to ticketed and
standing-approved writes. An absent, failed, truncated or unrecognized
preflight gives `not_started` and leaves any ticket unspent. Confirm that
the selected alias resolves to a whole disk on that connection.

Use the exact approved disk, operation and values. If the gateway
cannot identify a supported mutation for a disk check in the approved
text, preflight fails. Read the table again on the same connection
after attempting the write, whatever its exit
status. The batch can proceed only when the approved change is confirmed
and the write completed successfully. A failed postflight stops the
batch with a write already attempted. External changes between the
check and command remain possible. In particular an administrator can
replace the partition at a number before a delete. The checks do not
lock the disk. `sgdisk` itself refuses a used number or overlapping
range on creation.

## Sections 9.4 and 10. Codes and promises

The new codes have zero `detail`; `stage` and any `word` follow §9.
The order of the changed checks is net (immediate), §§7.1–7.4,
net (deferred), all `needs`, all `excludes`, §7.6 (ending with the
key comparison), §8.3 and §8.4.

- **Q1.** For a possible command every net candidate either passes the
  ordinary judgment or is the whole value word of a `DISK` argument
  that exactly matches an entry in the server's `disks` list. No other
  candidate is exempt, even in that word. The preliminary net remains
  independent of the table. The binding check depends on the reading.
- **Q4.** A possible command reports exactly the file and disk checks
  described in §8.4. A folder flag and the `APP` requirement apply to file
  checks only.
- **Q5.** The protocol 3 narrowing rules still hold. Removing `disks`
  entries cannot turn a `DENY` into a possible command. Adding one can
  admit a command only if the added disk is used as a `DISK` argument.
  It cannot turn a refused raw disk read into an allowed read.
- **P4 (§10.1).** A successful reading has the same value boundaries,
  keys and disk bindings in a larger valid table. Adding words to a
  suffix language cannot invalidate keys or affect their split. `RANGE`
  has no expandable list and `DISK` uses a fixed server list for this
  comparison. If a named exclusion's target is missing, the smaller
  table is bad. A valid smaller table reads the same used options and
  disk check flag as the larger one.

## Section 11. Wire format

Keep the framing, integer encoding, statuses, error precedence and
limits of protocol 3, apart from the changes below. Names with a `4`
suffix here identify layouts, not additional fields.

```text
option4 := name:bytes mode:u8 effect:u8 flags:u8 needs:bytes plain:list(bytes)
           excludes:bytes [ arg4 ]                         # arg4 only when mode is not 0
arg4    := kind:u8 flags:u8 words:list(bytes) parts:list(part)
           keySep:u8 keyMax:u16 rangeSep:u8 step:u64
server4 := words:list(bytes) units:list(bytes) roots:list(bytes) only:flag
           writes:list(list(bytes)) runs:list(run) uploads:list(bytes) disks:list(bytes)
check4  := kind:u8 path:bytes [ folder:flag ]               # folder only for kind 0
```

In `table4`, each node has the same layout with `slots:list(arg4)` and
`options:list(option4)`. `DISK_CHECK` is node flag bit 10. The new
argument kinds are `9 = DISK` and `10 = RANGE`. Check tags are
`0 = FILE_PARENT` and `1 = DISK`. Unknown check tags are invalid answers.
A reserved bit or unknown kind is `MALFORMED`. Legal scalar encodings
that violate the new table rules are `BAD_TABLE`. `excludes` is limited
like `needs` to 64 bytes. `disks` has at most 256 entries, each at most
256 bytes. These limits are checked before table and server semantics.
All other fields, including the order and size of the fields in
`answer`, are unchanged.

| Op | Name | Request after op | Response after `OK` |
|---|---|---|---|
| `0x10` | `hello` | protocol 3 hello layout | hello layout, protocol 4, ops `30 31 32 33 34` |
| `0x30` | `table` | tableId:raw[32] table4 | tableId:raw[32] nodes:u16 |
| `0x31` | `decide` | tableId:raw[32] table4 policy server4 context:bytes now:u64 tickets:list(ticket) directory:bytes command:bytes | tableId:raw[32] answer checks:list(check4) |
| `0x32` | `file` | tableId:raw[32] policy server4 path:bytes | tableId:raw[32] answer canonical:bytes |
| `0x33` | `upload` | tableId:raw[32] policy server4 context:bytes now:u64 tickets:list(ticket) path:bytes content:bytes | tableId:raw[32] answer |
| `0x34` | `parent` | tableId:raw[32] policy server4 file:bytes parent:bytes | tableId:raw[32] answer |

`hello` keeps the first-answer layout and ignores the incoming protocol
number and the 32 bytes after it, as in §11.7. A protocol 4 endpoint
answers 4 and uses only its own operation numbers after `hello`.
Protocol 3 and 4 endpoints can ship side by side. A gateway accepts only
the version and operation list it was built to use, with no fallback.
An endpoint returns `UNKNOWN_OPCODE` for the other version's operations.
