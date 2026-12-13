package routing

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/pins"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

type memPins struct {
	mu   sync.Mutex
	rows map[string]pins.Pin
}

func newMemPins() *memPins { return &memPins{rows: map[string]pins.Pin{}} }

func (m *memPins) Load(context.Context, int) ([]pins.Pin, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []pins.Pin
	for _, p := range m.rows {
		out = append(out, p)
	}
	return out, nil
}

func (m *memPins) Apply(_ context.Context, ups []pins.Pin, dels []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range ups {
		m.rows[p.Key] = p
	}
	for _, k := range dels {
		delete(m.rows, k)
	}
	return nil
}

func (m *memPins) size() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rows)
}

// age makes every pin look idle for d.
func (w *world) age(d time.Duration) {
	w.e.pins.mu.Lock()
	defer w.e.pins.mu.Unlock()
	for k, p := range w.e.pins.m {
		p.lastUsed = p.lastUsed.Add(-d)
		w.e.pins.m[k] = p
	}
}

func TestStalePinOnBusyTargetDoesNotWait(t *testing.T) {
	w := lockWorld(t)
	w.hold("k1")
	w.age(time.Hour)
	start := time.Now()
	res := w.must(conv(explicit))
	if res.Affinity != "new" || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("label %q after %v", res.Affinity, time.Since(start))
	}
}

func TestStalePinWithRoomStaysOnItsTarget(t *testing.T) {
	w := lockWorld(t)
	w.age(time.Hour)
	res := w.must(conv(explicit))
	if res.Affinity != "hit" || w.reqs["pa"].Header.Get("Authorization") != "Bearer secret-k1" {
		t.Fatalf("label %q, left the pinned key", res.Affinity)
	}
}

func TestStalePinStillFollowsTierOrder(t *testing.T) {
	m := model(virtualmodels.StrategyPriorityOverflow, []virtualmodels.Entry{ent("a", "pa", 1)}, []virtualmodels.Entry{ent("b", "pb", 1)})
	w := newWorld(t, m, affProv("pa", key("ka", 9, 1)), affProv("pb", key("kb", 9, 1)))
	w.e.pins.set(keyOf(derive("pk", "m", conv(explicit))), pin{entryID: "b", keyID: "kb", lastUsed: w.clk.now()})
	if res := w.must(conv(explicit)); res.Affinity != "hit" {
		t.Fatalf("fresh pin %q", res.Affinity)
	}
	w.age(time.Hour)
	if res := w.must(conv(explicit)); res.Affinity != "new" {
		t.Fatalf("stale pin %q", res.Affinity)
	}
	if want(t, w, "ba"); w.e.pins.m[keyOf(derive("pk", "m", conv(explicit)))].entryID != "a" {
		t.Fatal("pin did not move to the served target")
	}
}

func TestPinOfDeletedTargetRoutesNormally(t *testing.T) {
	w := twoRoundRobin(t)
	k := keyOf(derive("pk", "m", conv(explicit)))
	for _, p := range []pin{{entryID: "gone", keyID: "ka"}, {entryID: "a", keyID: "gone"}} {
		p.lastUsed = w.clk.now()
		w.e.pins.set(k, p)
		if res, err := w.ask("pk", conv(explicit)); err != nil || res.Status != 200 {
			t.Fatalf("pin %+v: %v %d", p, err, res.Status)
		}
	}
}

func TestPinsSurviveRestart(t *testing.T) {
	db := newMemPins()
	boot := func(w *world) {
		w.e = New(Deps{Models: w.e.models, Providers: w.e.providers, Settings: w.e.settings, Now: w.clk.now, Client: w.e.client, Pins: db})
		if err := w.e.StartPins(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	w := twoRoundRobin(t)
	boot(w)
	w.must(conv(`"session_id":"x",`))
	w.must(conv(`"session_id":"y",`))
	w.e.Close()
	if want(t, w, "ab"); db.size() != 2 {
		t.Fatalf("%d pins saved", db.size())
	}
	boot(w)
	if res := w.must(conv(`"session_id":"y",`)); res.Affinity != "hit" {
		t.Fatalf("pin lost on restart: %q", res.Affinity)
	}
	w.e.Close()
}

func TestPinStoreCapEvictsOldestInDbToo(t *testing.T) {
	db, now := newMemPins(), time.Unix(1000, 0)
	s := newPinStore(db, slog.Default())
	for i := range maxPins + 1 {
		s.set(fmt.Sprint("k", i), pin{entryID: "e", keyID: "k", lastUsed: now.Add(time.Duration(i) * time.Second)})
	}
	s.flush(context.Background())
	if _, ok := db.rows["k0"]; ok || db.size() != maxPins || len(s.m) != maxPins {
		t.Fatalf("db %d memory %d, oldest kept=%v", db.size(), len(s.m), ok)
	}
}
