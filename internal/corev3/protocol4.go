package corev3

import (
	"strconv"
	"strings"
)

// Protocol 4 (spec/core-v4.md) lands beside protocol 3. The functions below are
// the version 4 form of those without the 4. A Request holds the same operation
// constants in both versions, and only the byte on the wire differs.
// Explain answers both: a version 3 request can't hold a field of version 4.

const shift4 = 0x10 // from an operation of version 3 to that of version 4

// Core4 answers a question of protocol 4.
func Core4(body []byte) []byte                       { return respond(codec{v4: true}, body) }
func TableBody4(id [32]byte, t Table) ([]byte, byte) { return tableBody(codec{v4: true}, id, t) }
func EncodeRequest4(q Request) ([]byte, error)       { return encodeRequest(codec{v4: true}, q) }
func DecodeRequest4(body []byte) (Request, byte)     { return decodeRequest(codec{v4: true}, body) }
func EncodeResponse4(op byte, r Response) ([]byte, error) {
	return encodeResponse(codec{v4: true}, op, r)
}
func DecodeResponse4(op byte, body []byte) (Response, error) {
	return decodeResponse(codec{v4: true}, op, body)
}

// version gives what hello has to answer.
func (d *codec) version() (uint16, []byte) {
	if d.v4 {
		return 4, []byte{TableOp + shift4, Decide + shift4, File + shift4, Upload + shift4, Parent + shift4}
	}
	return 3, []byte{TableOp, Decide, File, Upload, Parent}
}

// op leaves 0, which no version uses, for an operation of the other version.
func (d *codec) op(v *byte) {
	if !d.v4 {
		d.u8(v, 255)
		return
	}
	w := *v
	if !d.read && w >= TableOp && w <= Parent {
		w += shift4
	}
	d.u8(&w, 255)
	if d.read {
		*v = Operation4(w)
	}
}

// Operation4 maps a protocol 4 wire byte to the common Request operation.
func Operation4(w byte) byte {
	switch {
	case w >= TableOp+shift4 && w <= Parent+shift4:
		return w - shift4
	case w == Hello:
		return Hello
	}
	return 0
}

func (d *codec) check(k *Check) {
	if !d.v4 {
		d.only4(k.Disk)
		d.str(&k.Path, 4096)
		d.flag(&k.Folder)
		return
	}
	d.flag(&k.Disk) // the tag: 0 = FILE_PARENT, 1 = DISK
	d.str(&k.Path, 4096)
	if !k.Disk {
		d.flag(&k.Folder)
	} else if k.Folder {
		d.malformed = true
	}
}

// punctuation is printable ASCII without the space, letters and digits.
func punctuation(b byte) bool { return b > ' ' && b < 127 && !letter(b) && !digit(b) }

func (a Arg) problem4() string {
	if a.KeySep == 0 {
		if a.KeyMax != 0 {
			return "key maximum without a separator"
		}
	} else {
		switch a.Kind {
		case Number, Word, Text, Pattern, Range:
		default:
			return "this kind of argument has no key"
		}
		if !punctuation(a.KeySep) {
			return "key separator is not punctuation"
		}
	}
	if a.Kind != Range {
		if a.RangeSep != 0 || a.Step != 0 {
			return "only a range has a range separator and a step"
		}
	} else if !punctuation(a.RangeSep) || a.Step < 1 || a.Step > 999_999_999_999_999 {
		return "range needs a punctuation separator and a step of 1 to 15 digits"
	}
	return ""
}

func (n Node) oneDisk() bool {
	return n.Kind == Leaf && n.Min == 1 && n.Max == 1 && len(n.Slots) == 1 && n.Slots[0].Kind == Disk
}

// validDisk accepts the spelling of a whole disk below /dev/disk/by-id. The
// owner of the server vouches that the name leads to one.
func validDisk(s string) bool {
	name, ok := strings.CutPrefix(s, "/dev/disk/by-id/")
	if !ok || name == "" || name == "." || name == ".." || !Printable(name, 33) || strings.ContainsAny(name, "/*?[]") {
		return false
	}
	base := strings.TrimRight(name, "0123456789")
	return base == name || !strings.HasSuffix(base, "-part")
}

// canonical reads a positive decimal number of at most 15 digits, without a
// sign or a zero at its start.
func canonical(s string) (uint64, bool) {
	if len(s) > 15 || !digits(s) || s[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

func (a Arg) key(v string) (key, suffix string, ok bool) {
	return strings.Cut(v, string(rune(a.KeySep)))
}

// suffix checks the key of a value and gives what stands after it.
func (a Arg) suffix(v string) (string, bool) {
	key, suffix, ok := a.key(v)
	if !ok || key == "" {
		return "", false
	}
	if a.KeyMax != 0 {
		if n, ok := canonical(key); !ok || n > uint64(a.KeyMax) {
			return "", false
		}
	}
	return suffix, true
}

// span holds for a multiple of the step and a larger number after it.
func (a Arg) span(v string) bool {
	first, second, _ := strings.Cut(v, string(rune(a.RangeSep)))
	start, ok1 := canonical(first)
	end, ok2 := canonical(second)
	return ok1 && ok2 && start%a.Step == 0 && end > start
}

// sameKeys stops the stage at the first key that differs from the first one.
func (r *reading) sameKeys() bool {
	first := ""
	for i, a := range r.args {
		if a.kind.KeySep == 0 {
			continue
		}
		key, _, _ := a.kind.key(a.v)
		if first == "" { // no key is empty
			first = key
		} else if key != first {
			r.Row = a.row
			r.stop(Forbidden, ValuesDiffer, i)
			return false
		}
	}
	return true
}
