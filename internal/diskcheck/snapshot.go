// Package diskcheck validates the fixed disk reads in spec/sgdisk-output.md.
package diskcheck

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type geometry struct {
	device, guid                                          string
	sectors, capacity, tableFirst, tableLast, first, last uint64
}

type partition struct {
	first, last uint64
	code, name  string
}

type Snapshot struct {
	geometry
	alignment uint64
	rows      map[uint64]partition
}

// Every integer, including the integer part of a display size, must fit a
// uint64. Capture those parts too, even though display sizes are not compared.
const (
	positive = `([1-9][0-9]{0,19})`
	unsigned = `(0|[1-9][0-9]{0,19})`
	size     = unsigned + `(?: bytes|\.[0-9] [KMGTPE]iB)`
)

var (
	header = regexp.MustCompile(`^Disk ([!-~]+): ` + positive + ` sectors, ` + size + `\n` +
		`(?:Model: [ -~]+\n)?` +
		`Sector size \((?:logical\): 512|logical/physical\): 512/512) bytes\n` +
		`Disk identifier \(GUID\): ([0-9A-F]{8}(?:-[0-9A-F]{4}){3}-[0-9A-F]{12})\n` +
		`Partition table holds up to ` + positive + ` entries\n` +
		`Main partition table begins at sector ` + positive + ` and ends at sector ` + positive + `\n` +
		`First usable sector is ` + positive + `, last usable sector is ` + positive + `\n` +
		`Partitions will be aligned on ` + positive + `-sector boundaries\n` +
		`Total free space is ` + unsigned + ` sectors \(` + size + `\)\n\n` +
		`Number  Start \(sector\)    End \(sector\)  Size       Code  Name\n`)
	row    = regexp.MustCompile(`^ *` + positive + ` +` + positive + ` +` + positive + ` +` + size + ` +([0-9A-F]{4})  ([ -~]*)\n$`)
	verify = regexp.MustCompile(`^\nNo problems found\. ` + unsigned + ` free sectors \(` + size + `\) available in ` + unsigned +
		`\nsegments, the largest of which is ` + unsigned + ` \(` + size + `\) in size\.\n$`)
)

// The caller checks the shape before converting any captures.
func numbers(fields ...string) ([]uint64, bool) {
	values := make([]uint64, len(fields))
	for i, field := range fields {
		n, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return nil, false
		}
		values[i] = n
	}
	return values, true
}

// Parse accepts a complete C-locale print and verify of the same whole disk.
func Parse(device, alias, printText, verifyText string) (Snapshot, bool) {
	h := header.FindStringSubmatch(printText)
	v := verify.FindStringSubmatch(verifyText)
	if device == "" || h == nil || h[1] != alias || v == nil {
		return Snapshot{}, false
	}
	n, ok := numbers(h[2], h[3], h[5], h[6], h[7], h[8], h[9], h[10], h[11], h[12])
	if !ok {
		return Snapshot{}, false
	}
	g := geometry{device: device, guid: h[4], sectors: n[0], capacity: n[2], tableFirst: n[3], tableLast: n[4], first: n[5], last: n[6]}
	if g.tableFirst <= 1 || g.tableFirst > g.tableLast || g.tableLast >= g.first || g.first > g.last || g.last >= g.sectors-1 {
		return Snapshot{}, false
	}
	s := Snapshot{geometry: g, alignment: n[7], rows: make(map[uint64]partition)}
	var previous uint64
	var ordered []partition
	for line := range strings.Lines(printText[len(h[0]):]) {
		m := row.FindStringSubmatch(line)
		if m == nil {
			return Snapshot{}, false
		}
		fields, ok := numbers(m[1:5]...)
		if !ok || fields[0] <= previous || fields[0] > g.capacity {
			return Snapshot{}, false
		}
		previous = fields[0]
		part := partition{fields[1], fields[2], m[5], m[6]}
		s.rows[previous] = part
		ordered = append(ordered, part)
	}

	// last < sectors-1 leaves room for the exclusive end even at MaxUint64.
	slices.SortFunc(ordered, func(a, b partition) int { return cmp.Compare(a.first, b.first) })
	var total, segments, largest uint64
	cursor := g.first
	gap := func(end uint64) {
		if end > cursor {
			total += end - cursor
			segments++
			largest = max(largest, end-cursor)
		}
	}
	for _, part := range ordered {
		if part.first < cursor || part.first > part.last || part.last > g.last {
			return Snapshot{}, false
		}
		gap(part.first)
		cursor = part.last + 1
	}
	gap(g.last + 1)
	counts, ok := numbers(v[1:]...)
	if !ok || n[8] != total || counts[0] != total || counts[2] != segments || counts[3] != largest {
		return Snapshot{}, false
	}
	return s, true
}
