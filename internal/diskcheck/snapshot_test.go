package diskcheck

import (
	"strings"
	"testing"
)

const (
	alias   = "/dev/disk/by-id/example-disk-a"
	printed = `Disk /dev/disk/by-id/example-disk-a: 16384 sectors, 8.0 MiB
Model: Test Disk
Sector size (logical/physical): 512/512 bytes
Disk identifier (GUID): 01234567-89AB-CDEF-8123-456789ABCDEF
Partition table holds up to 128 entries
Main partition table begins at sector 2 and ends at sector 33
First usable sector is 34, last usable sector is 16350
Partitions will be aligned on 2048-sector boundaries
Total free space is 12221 sectors (6.0 MiB)

Number  Start (sector)    End (sector)  Size       Code  Name
   1   8192  10239  1.0 MiB  EF00  EFI system` + "  \n" +
		"   3   2048   4095  1.0 MiB  BF01  \n"
	verified = `
No problems found. 12221 free sectors (6.0 MiB) available in 3
segments, the largest of which is 6111 (3.0 MiB) in size.
`
)

func TestExactGrammar(t *testing.T) {
	s, ok := Parse("device", alias, printed, verified)
	if !ok || s.rows[1].name != "EFI system  " || s.rows[3].name != "" {
		t.Fatal(s)
	}
	for _, print := range []bool{false, true} {
		base := verified
		if print {
			base = printed
		}
		for i := 0; i <= len(base); i++ {
			if i > 0 && base[i-1] != '\n' {
				continue
			}
			for _, extra := range []string{"\n", "WARNING\n", "success\n", "\x00\n"} {
				text := base[:i] + extra + base[i:]
				p, v := printed, text
				if print {
					p, v = text, verified
				}
				if _, ok := Parse("device", alias, p, v); ok {
					t.Errorf("accepted extra line %q at %d, print=%v", extra, i, print)
				}
			}
		}
	}
	for _, bad := range []string{strings.TrimSuffix(printed, "\n"), strings.ReplaceAll(printed, "\n", "\r\n"),
		strings.Replace(printed, alias, alias+"x", 1), strings.Replace(printed, "512/512", "512/4096", 1),
		strings.Replace(printed, "8.0 MiB", "18446744073709551616 bytes", 1), strings.Replace(printed, "16384", "18446744073709551616", 1),
		strings.Replace(printed, "16384", "16351", 1), strings.Replace(printed, "sector 2 ", "sector 1 ", 1),
		strings.Replace(printed, "34,", "33,", 1), strings.Replace(printed, "12221", "12222", 1),
		strings.Replace(printed, "   3 ", "   1 ", 1), strings.Replace(printed, "   3 ", " 129 ", 1),
		strings.Replace(printed, "8192", "4095", 1), strings.Replace(printed, "4095", "2047", 1),
		strings.Replace(printed, "EF00  ", "EF00 ", 1), strings.Replace(printed, "EFI", "E\tI", 1),
	} {
		if _, ok := Parse("device", alias, bad, verified); ok {
			t.Errorf("accepted bad print %q", bad)
		}
	}
	for _, bad := range []string{strings.TrimSuffix(verified, "\n"), verified[1:], strings.Replace(verified, "12221", "012221", 1),
		strings.Replace(verified, "12221", "12220", 1), strings.Replace(verified, "in 3", "in 4", 1), strings.Replace(verified, "6111", "6110", 1)} {
		if _, ok := Parse("device", alias, printed, bad); ok {
			t.Errorf("accepted bad verify %q", bad)
		}
	}
}

func TestExpectedTable(t *testing.T) {
	s, ok := Parse("device", alias, printed, verified)
	if !ok {
		t.Fatal("bad fixture")
	}
	const add = "sgdisk --new=2:4096:6143 --typecode=2:EF02"
	plan := func(command string) (Snapshot, bool) {
		c, ok := Mutation(strings.Fields(command+" "+alias), alias)
		if !ok {
			return Snapshot{}, false
		}
		return s.Expected(c)
	}
	for _, cmd := range []string{"sgdisk --print", "other --delete=1", "sgdisk --delete=2", "sgdisk --delete=01",
		"sgdisk --delete=1 --delete=3", "sgdisk --new=2:4096:6143", "sgdisk --new=2:4096:6143 --typecode=1:EF02",
		"sgdisk --new=1:4096:6143 --typecode=1:EF02", "sgdisk --new=129:4096:6143 --typecode=129:EF02",
		"sgdisk --new=2:4096:8192 --typecode=2:EF02", "sgdisk --new=2:4096:16351 --typecode=2:EF02",
		"sgdisk --new=2:4097:6143 --typecode=2:EF02", "sgdisk --new=2:4096:6143 --typecode=2:FFFF",
	} {
		if _, ok := plan(cmd); ok {
			t.Error("accepted", cmd)
		}
	}
	expected, ok := plan(add)
	reordered, ok2 := plan("sgdisk --typecode=2:EF02 --new=2:4096:6143")
	if !ok || !ok2 || !expected.Matches(reordered) || expected.Matches(s) || expected.rows[2] != (partition{4096, 6143, "EF02", ""}) {
		t.Fatal(expected, reordered)
	}
	del, ok := plan("sgdisk --delete=1")
	if !ok || len(del.rows) != 1 || del.rows[3] != s.rows[3] || len(s.rows) != 2 {
		t.Fatal(del)
	}
	for _, edit := range []func(*Snapshot){
		func(p *Snapshot) { p.device = "other" }, func(p *Snapshot) { p.guid = "other" }, func(p *Snapshot) { p.sectors++ },
		func(p *Snapshot) { p.capacity++ }, func(p *Snapshot) { p.first++ }, func(p *Snapshot) { p.tableLast-- },
		func(p *Snapshot) { delete(p.rows, 1) }, func(p *Snapshot) { v := p.rows[1]; v.name = strings.TrimSpace(v.name); p.rows[1] = v },
		func(p *Snapshot) { v := p.rows[2]; v.last--; p.rows[2] = v },
	} {
		other, _ := plan(add)
		edit(&other)
		if expected.Matches(other) {
			t.Fatal("missed a second change")
		}
	}
	s.alignment = 8192
	if _, ok := plan(add); ok {
		t.Fatal("ignored printed alignment")
	}
}

func TestFullDisk(t *testing.T) {
	head, _, _ := strings.Cut(printed, "   1   8192")
	head = strings.Replace(head, "12221 sectors (6.0 MiB)", "0 sectors (0 bytes)", 1)
	p := head + "1 34 16350 8.0 MiB BF01  \n"
	v := "\nNo problems found. 0 free sectors (0 bytes) available in 0\nsegments, the largest of which is 0 (0 bytes) in size.\n"
	if _, ok := Parse("device", alias, p, v); !ok {
		t.Fatal("refused a full disk")
	}
	if _, ok := Parse("device", alias, p, strings.Replace(v, "in 0", "in 1", 1)); ok {
		t.Fatal("accepted an invented gap")
	}
}
