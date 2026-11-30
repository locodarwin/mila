package syncer

import (
	"testing"

	"github.com/locodarwin/mila/server/internal/db"
)

// laterPairs came after migration 38, made as hashes of the pair from the
// first: the migration has nothing to move in them, and their tables are
// not there yet when it runs.
var laterPairs = map[string]bool{"task_file": true, "page_file": true}

// Migration 38 moves pair rows by db.PairTables, which must be these.
func TestPairTablesAreTheSyncers(t *testing.T) {
	if len(db.PairTables)+len(laterPairs) != len(pairs) {
		t.Fatalf("db.PairTables has %d tables and %d came later, syncer %d pairs", len(db.PairTables), len(laterPairs), len(pairs))
	}
	for _, p := range db.PairTables {
		pair, ok := pairs[p.Entity]
		if !ok || laterPairs[p.Entity] || entities[p.Entity] == nil || entities[p.Entity].table != p.Table || pair != [2]string{p.A, p.B} {
			t.Errorf("db.PairTables has %+v; syncer has %v in %s", p, pair, entities[p.Entity].table)
		}
	}
	for name := range laterPairs {
		if _, ok := pairs[name]; !ok {
			t.Errorf("%s is no pair", name)
		}
	}
}
