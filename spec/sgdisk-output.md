# Partition disk check

This is the gateway contract for the `DISK` check in
[protocol 4](core-v4.md). The core has no connection to the disk.

## Read protocol

On the connection that will perform the write, resolve the approved
by-id alias to a whole block disk and keep its device identity for the
check. Use the exact alias in the fixed reads `sgdisk --print DISK` and
`sgdisk --verify DISK`, as separate calls. Use a trusted `sgdisk`
executable, pass the disk as a single argument, and set `LC_ALL=C`.
Capture exit status, stdout and stderr independently, without a
terminal. Bound read time and output. A timeout, read error, truncation
or identity change fails the check.

Both reads must exit 0 and have **zero bytes** of stderr. Accept only a
complete match of each stdout grammar below. Any unrecognized byte,
including a line before, between or after the required lines, fails the
check. A diagnostic from the write itself cannot satisfy either read.

## Stdout grammar

Each line, including the last, ends with exactly LF. A blank line has no
bytes before LF. Tokens in angle brackets are placeholders. Literal
text, case, punctuation and line order count.

- `uint` is `0` or `[1-9][0-9]*`, at most 20 digits and at most
  18446744073709551615. `pos` is a nonzero `uint`. Use exact integers
  for the comparisons and arithmetic below.
- `size` is `<uint> bytes` or `<uint>.<digit> <unit>`, with unit
  `KiB`, `MiB`, `GiB`, `TiB`, `PiB` or `EiB`. These are display
  fields. Use sector counts for arithmetic.
- `guid` is uppercase hexadecimal in groups of lengths 8-4-4-4-12.
  `code` is four uppercase hexadecimal digits.
- `alias` must exactly equal the argument to the fixed command.
  The replay test substitutes its exact image filename for that field.
- `text` contains only printable ASCII bytes `0x20..0x7E`.
  A model is nonempty. A partition name can be empty. Keep the name
  exactly as printed, including any trailing spaces.

### Print

    Disk <alias>: <pos> sectors, <size>
    [Model: <text>]
    Sector size (logical): 512 bytes
    Disk identifier (GUID): <guid>
    Partition table holds up to <pos> entries
    Main partition table begins at sector <pos> and ends at sector <pos>
    First usable sector is <pos>, last usable sector is <pos>
    Partitions will be aligned on <pos>-sector boundaries
    Total free space is <uint> sectors (<size>)

    Number  Start (sector)    End (sector)  Size       Code  Name
    [partition rows, zero or more]

Brackets denote optional lines or rows. The sector line can instead
be exactly `Sector size (logical/physical): 512/512 bytes`. Every other
sector size, including 4096, is refused. The model and logical/physical
forms account for block-device output. The image runs exercise the
logical-only form and test the other forms with synthetic text.

A partition row may have leading ASCII spaces before its number. It has
at least one space between each of its five fields `number start end size code`, and
exactly two ASCII spaces after the code before the name. The first
three fields are `pos` and the last is `code`. Tabs are never padding.
The disk size, disk GUID, capacity, main table range, usable range,
alignment, free count, and partition rows must all be present.

The sector ranges in the print are inclusive. The main table range
must be ordered and start after sector 1. The usable range must be
ordered, start after the main table, and end before the last disk
sector. Partition numbers must be strictly increasing and within
the declared capacity. Every partition must have an ordered range
inside the usable range. Sorted by sector, the ranges must be
disjoint. Count the total free sectors, the number of contiguous free
segments and the largest such segment in the usable range. The
reported total must agree with that count.

### Verify

The output starts with one blank line followed by these two lines.

    No problems found. <uint> free sectors (<size>) available in <uint>
    segments, the largest of which is <uint> (<size>) in size.

Each of the three counts must agree with the print-derived count.
With no free space all three counts are zero. `sgdisk` can print this
banner after announcing in-memory GPT creation, MBR conversion or
recovery. Any such message fails the check.

## Preflight and postflight

A clean print and verify give the preflight snapshot. For creation,
the requested number must be at most the table capacity and absent
from the table, the requested range must lie in the usable region and
intersect no partition, and START must also satisfy the alignment
printed by `sgdisk`. For deletion the exact requested number must
exist. A failed preflight records `not_started`, uses no ticket and
runs no mutation. A normal read-only user `--print` does not run
this preflight.

After an attempted mutation, use both fixed reads again, with the
same acceptance rules. Compare the disk identity, sector count,
disk GUID, table capacity, main table range and usable range. These
must match. Compare partition rows by number, inclusive bounds, type
code and printed name. Creation must add exactly the requested
number, START, END and type code with an empty printed name, leaving
every previous row equal.
Deletion must remove exactly the requested number and leave every
other row equal. Alignment and display sizes are derived values.
The comparison covers the GPT fields visible to these reads.

Any unconfirmed or different result halts the batch, even if the
mutation returned 0. A mutation error also halts the batch, even if
the reads show the requested change. A valid END need not be aligned
by the core. On the tested version, some such ends produce a
`Caution` during the next verify. The exact change may already be on
disk in this case, and the batch halts because the postflight failed.
The gateway must report that the write was attempted and must preserve
the approved END.

## Image evidence

The [image trial](../conformance/v4/README.md) uses GPT fdisk `sgdisk`
1.0.10 from Debian package `gdisk=1.0.10-2`, regular image files and
no host disk or loop device. It covers an empty GPT, a populated GPT,
an exact add and delete, and rejected used-number, out-of-capacity,
overlap and out-of-range writes. It also reproduces these misleading
read outcomes.

| Image | Exit status | Why the disk check fails |
| --- | --- | --- |
| Blank | 0 | Print and verify announce creation of a GPT in memory |
| MBR only | 0 | Both reads announce conversion in memory |
| Corrupt primary GPT, good backup | 0 | Recovery messages on stdout and stderr |
| Image grown after GPT creation | 0 | Verify reports an out-of-place backup header |
| Partition created with an unaligned end | 0 | Verify warns ahead of its success banner |

Only the accepted grammar defines success. An unrecognized variant
fails closed at the gateway.
