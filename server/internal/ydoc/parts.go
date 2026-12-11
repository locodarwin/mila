package ydoc

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxParts is how many structs and delete ranges one update may hold. In
// memory each costs far more than its bytes (a delete range of three bytes
// takes about 300), so an update of a few megabytes could take hundreds;
// a person's edits, a paste of a long page included, hold far fewer.
const maxParts = 100_000

// MaxParts is how many parts one update may hold (Check).
const MaxParts = maxParts

// ErrTooManyParts means an update holds more parts than maxParts.
var ErrTooManyParts = errors.New("ydoc: update has too many parts")

// Parts is how many structs and delete ranges an update holds, counted
// without building any of them, at a cost in line with its length. It
// stops counting once there are more than limit, so the answer is only
// exact up to there.
func Parts(update []byte, limit int) int {
	n, _ := countPartsUpTo(update, limit)
	return n
}

// countParts counts a V1 update's structs and delete ranges without
// building any of them. It reads only as far as it needs: an update it
// cannot follow is left to the full decoder to judge. Every count it reads
// is held to the bytes left and every loop stops once the reader is bad,
// so whatever the bytes, it takes time in line with their length.
func countParts(update []byte) (int, bool) { return countPartsUpTo(update, maxParts) }

func countPartsUpTo(update []byte, limit int) (int, bool) {
	n, r := scanParts(update, limit)
	return n, !r.bad
}

// scanParts counts an update's parts as countParts does, and leaves the
// reader saying what else it saw.
func scanParts(update []byte, limit int) (int, *partReader) {
	r := &partReader{b: update}
	n := 0
	groups := r.count()
	for range groups {
		structs := r.count()
		r.uint() // client
		r.uint() // clock
		if n += structs; n > limit || r.bad {
			return n, r
		}
		for range structs {
			info := r.byte()
			switch info & 0x1f {
			case 0, 10: // GC, skip
				r.uint()
			default:
				r.item(info)
			}
			if r.bad {
				return n, r
			}
		}
	}
	clients := r.count()
	for range clients {
		r.uint() // client
		ranges := r.count()
		if n += ranges; n > limit || r.bad {
			return n, r
		}
		for range ranges {
			r.uint()
			r.uint()
			if r.bad {
				return n, r
			}
		}
	}
	return n, r
}

type partReader struct {
	b   []byte
	at  int
	bad bool
	// badLink says a link's attributes are not what the editor reads: an
	// address or a title that is not text (linkAttrs).
	badLink bool
}

func (r *partReader) byte() byte {
	if r.at >= len(r.b) {
		r.bad = true
		return 0
	}
	c := r.b[r.at]
	r.at++
	return c
}

// uint reads a lib0 varuint (a varint is skipped the same way).
func (r *partReader) uint() uint64 {
	var v uint64
	for shift := 0; shift < 64; shift += 7 {
		c := r.byte()
		v |= uint64(c&0x7f) << shift
		if c < 0x80 || r.bad {
			return v
		}
	}
	r.bad = true
	return 0
}

// count reads how many of something follow. Each takes at least a byte, so
// a count larger than the bytes left is bad, and is read as none: a loop
// over it could otherwise run on long after the bytes ran out.
func (r *partReader) count() int {
	c := r.uint()
	if r.bad || c > uint64(len(r.b)-r.at) {
		r.bad = true
		return 0
	}
	return int(c)
}

func (r *partReader) skip(n uint64) {
	if n > uint64(len(r.b)-r.at) {
		r.bad = true
		return
	}
	r.at += int(n)
}

func (r *partReader) str() { r.skip(r.uint()) }

// text reads a string's bytes.
func (r *partReader) text() []byte {
	n := r.uint()
	if r.bad || n > uint64(len(r.b)-r.at) {
		r.bad = true
		return nil
	}
	out := r.b[r.at : r.at+int(n)]
	r.at += int(n)
	return out
}

func (r *partReader) item(info byte) {
	if info&0x80 != 0 { // origin
		r.uint()
		r.uint()
	}
	if info&0x40 != 0 { // right origin
		r.uint()
		r.uint()
	}
	if info&0xc0 == 0 {
		if r.uint() == 1 {
			r.str() // parent's name
		} else {
			r.uint() // parent's ID
			r.uint()
		}
		if info&0x20 != 0 {
			r.str() // parentSub
		}
	}
	switch info & 0x1f {
	case 1: // deleted
		r.uint()
	case 2: // JSON
		for range r.count() {
			r.str()
			if r.bad {
				return
			}
		}
	case 3, 4, 5: // binary, string, embed
		r.str()
	case 6: // format: its mark's name, and its attributes as JSON
		name, attrs := r.text(), r.text()
		if markName(string(name)) == "link" && !r.bad && !linkAttrs(attrs) {
			r.badLink = true
		}
	case 7: // type
		if ref := r.uint(); ref == 3 || ref == 5 {
			r.str()
		}
	case 8: // any
		for range r.count() {
			r.any(0)
			if r.bad {
				return
			}
		}
	case 9: // doc
		r.str()
		r.any(0)
	default:
		r.bad = true
	}
}

// any skips one lib0 "any" value.
func (r *partReader) any(depth int) {
	if depth > 64 {
		r.bad = true
		return
	}
	switch r.byte() {
	case 127, 126, 121, 120: // undefined, null, false, true
	case 125: // varint
		r.uint()
	case 124:
		r.skip(4)
	case 123, 122:
		r.skip(8)
	case 119, 116: // string, bytes
		r.str()
	case 118: // object
		for range r.count() {
			r.str()
			r.any(depth + 1)
			if r.bad {
				return
			}
		}
	case 117: // array
		for range r.count() {
			r.any(depth + 1)
			if r.bad {
				return
			}
		}
	default:
		r.bad = true
	}
}

// hashedMark is the end of a format's key that y-tiptap gives a mark which
// may overlap another of its kind, and takes off again to find the mark.
var hashedMark = regexp.MustCompile(`--[a-zA-Z0-9+/=]{8}$`)

// markName is the mark a format's key names, as y-tiptap reads it
// (yattr2markname): without a hashed ending (link--Ab12+/=x is a link), and
// since JavaScript's . stops at a line end there, only what follows the
// last line end before it.
func markName(key string) string {
	if !hashedMark.MatchString(key) {
		return key
	}
	name := key[:len(key)-len("--")-8]
	if i := strings.LastIndexAny(name, "\n\r\u2028\u2029"); i >= 0 {
		_, size := utf8.DecodeRuneInString(name[i:])
		name = name[i+size:]
	}
	return name
}

// linkAttrs says whether a link mark's attributes, as JSON, are what the
// editor reads: none (the mark taken off), or an address and a title that
// are text or null. A link whose address is a number stops the editor
// drawing the document at all, for everyone who opens it.
func linkAttrs(raw []byte) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	if v == nil {
		return true
	}
	attrs, ok := v.(map[string]any)
	if !ok {
		return false
	}
	for _, name := range []string{"href", "title"} {
		switch attrs[name].(type) {
		case nil, string:
		default:
			return false
		}
	}
	return true
}
