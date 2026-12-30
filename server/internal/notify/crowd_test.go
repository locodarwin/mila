package notify_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// A comment that names a crowd nobody knows is little work, and one who is there still hears.
func TestACommentNamingACrowd(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		task := w.task("owner", w.project, "Fence", nil)
		var b strings.Builder
		b.WriteString(w.mention("member") + " see [x](/?task=" + task + ") ")
		for b.Len() < 9_000 {
			b.WriteString("@[a](user:" + uuid.NewString() + ") ")
		}
		for n := 0; b.Len() < 19_000; n++ {
			fmt.Fprintf(&b, "[a](/?task=%s) ", uuid.NewString())
		}
		w.comment("owner", task, b.String())
		at := time.Now()
		w.run()
		if took := time.Since(at); took > 3*time.Second {
			t.Errorf("it took %s", took)
		}
		want(t, w.inbox("member"), "mention: Shawn mentioned you in Fence")
		page, err := w.svc.List(w.ctx, w.users["member"], "", 1)
		must(t, err)
		if !strings.Contains(page.Items[0].Body, "see Fence") {
			t.Errorf("it says %q", page.Items[0].Body)
		}
	})
}
