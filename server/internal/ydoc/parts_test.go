package ydoc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// editorsUpdates is the editor's own updates, from shared/doc-vectors.json,
// by the name of their case.
func editorsUpdates(t testing.TB) map[string][][]byte {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../shared/doc-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Yjs []struct {
			Name    string   `json:"name"`
			Updates []string `json:"updates"`
		} `json:"yjs"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out := map[string][][]byte{}
	for _, c := range v.Yjs {
		for _, u := range c.Updates {
			b, err := base64.StdEncoding.DecodeString(u)
			if err != nil {
				t.Fatal(err)
			}
			out[c.Name] = append(out[c.Name], b)
		}
	}
	return out
}

// The editor's own updates read to the end, and what they hold is counted.
func TestCountPartsReadsTheEditorsUpdates(t *testing.T) {
	read := 0
	for name, updates := range editorsUpdates(t) {
		for _, b := range updates {
			n, ok := countParts(b)
			if !ok || n == 0 {
				t.Errorf("%s: read %v, %d parts", name, ok, n)
			}
			read++
		}
	}
	if read < 10 {
		t.Fatalf("only %d updates in the vectors", read)
	}
	// And the server's own: a long document written whole, and compacted.
	long := strings.Repeat("A paragraph with **bold** and a [link](/?task=00000000-0000-4000-8000-000000000001).\n\n", 2000)
	u, err := Replace(nil, Parse(long), 7)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := Compact(u)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{u, merged} {
		if n, ok := countParts(b); !ok || n == 0 || n > maxParts {
			t.Errorf("a long document: read %v, %d parts", ok, n)
		}
		if err := Check(b); err != nil {
			t.Errorf("a long document is refused: %v", err)
		}
	}
}

// An update of a few hundred thousand one-character deletions is refused
// before it is built, at a cost in line with its size.
func TestCheckRefusesAnUpdateOfTooManyParts(t *testing.T) {
	// No structs, and a delete set of one client with maxParts+5 ranges of
	// one character each, a few bytes apiece.
	varuint := func(b []byte, v uint64) []byte {
		for v >= 0x80 {
			b = append(b, byte(v)|0x80)
			v >>= 7
		}
		return append(b, byte(v))
	}
	u := varuint(nil, 0)
	u = varuint(u, 1)
	u = varuint(u, 9)
	u = varuint(u, maxParts+5)
	for i := range uint64(maxParts + 5) {
		u = varuint(u, 2*i)
		u = varuint(u, 1)
	}
	if _, err := load(1, false, u); err != nil {
		t.Fatalf("the update is not one Yjs reads: %v", err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	err := Check(u)
	runtime.ReadMemStats(&after)
	if err != ErrTooManyParts {
		t.Fatalf("Check = %v", err)
	}
	if took := after.TotalAlloc - before.TotalAlloc; took > 1<<20 {
		t.Errorf("refusing an update of %d KB took %d KB", len(u)>>10, took>>10)
	}
}

// varuint appends v as a lib0 varuint.
func varuint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// promptly fails the test when f has not returned within a few seconds, so
// a check that loops on forever fails the suite rather than hanging it.
func promptly(t testing.TB, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return", what)
	}
}

// An update that claims more of something than its bytes could hold is
// let go of at once. Each of these once kept the check, and the database
// transaction around it, busy for as long as the server ran.
func TestCountPartsStopsWhenTheBytesRunOut(t *testing.T) {
	huge := uint64(1<<63 - 1)
	// One group of one struct from client 1 at clock 0, in a root type
	// named "", with the info byte and count that follow.
	item := func(info byte, count uint64) []byte {
		return varuint([]byte{1, 1, 1, 0, info, 1, 0}, count)
	}
	cases := map[string][]byte{
		"JSON values":       item(2, huge),
		"any values":        item(8, huge),
		"an any array":      append([]byte{1, 1, 1, 0, 8, 1, 0, 1, 117}, varuint(nil, huge)...),
		"an any object":     append([]byte{1, 1, 1, 0, 8, 1, 0, 1, 118}, varuint(nil, huge)...),
		"delete ranges":     varuint([]byte{0, 1, 1}, 1<<63),
		"more delete":       varuint([]byte{0, 1, 1}, 1<<64-1),
		"structs":           varuint([]byte{1}, 1<<63),
		"groups":            varuint(nil, 1<<64-1),
		"delete clients":    varuint([]byte{0}, 1<<64-1),
		"a struct's length": varuint([]byte{1, 1, 1, 0, 0}, 1<<64-1),
	}
	for name, u := range cases {
		t.Run(name, func(t *testing.T) {
			promptly(t, "the check", func() {
				if n, ok := countParts(u); ok || n < 0 || n > len(u) {
					t.Errorf("read %v, %d parts", ok, n)
				}
				if err := Check(u); err == nil {
					t.Error("an update that is not whole is accepted")
				}
			})
		})
	}
}

// Every update cut short ends the check, whatever byte it is cut at.
func TestCheckEndsOnEveryCutOfAnUpdate(t *testing.T) {
	md := "# A heading\n\nA paragraph with **bold**, *italic*, `code` and a [link](/?task=00000000-0000-4000-8000-000000000001).\n\n- [ ] a task\n- [x] done\n\n> quoted\n"
	u, err := Replace(nil, Parse(md), 7)
	if err != nil {
		t.Fatal(err)
	}
	updates := [][]byte{u}
	for _, us := range editorsUpdates(t) {
		updates = append(updates, us...)
	}
	for _, b := range updates {
		for i := range len(b) {
			promptly(t, fmt.Sprintf("a cut at %d of %d bytes", i, len(b)), func() {
				if n, _ := countParts(b[:i]); n < 0 || n > i {
					t.Errorf("a cut at %d: %d parts", i, n)
				}
				_ = Check(b[:i])
			})
		}
	}
}

// Too many structs are refused before they are built, as too many delete
// ranges are.
func TestCheckRefusesTooManyStructs(t *testing.T) {
	u := varuint(nil, 1)
	u = varuint(u, maxParts+5)
	u = varuint(u, 9)
	u = varuint(u, 0)
	for range maxParts + 5 {
		u = append(u, 0, 1) // a GC struct of one
	}
	u = varuint(u, 0)
	if _, err := load(1, false, u); err != nil {
		t.Fatalf("the update is not one Yjs reads: %v", err)
	}
	if err := Check(u); err != ErrTooManyParts {
		t.Fatalf("Check = %v", err)
	}
}

// Whatever the bytes, the check ends, and never counts more parts than
// there are bytes.
func FuzzCheck(f *testing.F) {
	for _, us := range editorsUpdates(f) {
		for _, u := range us {
			f.Add(u)
		}
	}
	f.Add([]byte{1, 1, 1, 0, 2, 1, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f})
	f.Add([]byte{1, 1, 1, 0, 8, 1, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f})
	f.Add(varuint([]byte{0, 1, 1}, 1<<63))
	f.Fuzz(func(t *testing.T, u []byte) {
		promptly(t, "the check", func() {
			if n, _ := countParts(u); n < 0 || n > len(u) {
				t.Errorf("%d parts in %d bytes", n, len(u))
			}
			_ = Check(u)
		})
	})
}
