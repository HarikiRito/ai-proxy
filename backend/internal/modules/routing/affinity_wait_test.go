package routing

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

// lockWorld pins one conversation to pa/k1 under a real clock (the wait uses timers); pa also has a sibling key k2.
func lockWorld(t *testing.T) *world {
	t.Helper()
	m := model(virtualmodels.StrategyRoundRobin, []virtualmodels.Entry{ent("a", "pa", 1), ent("b", "pb", 1)})
	w := newWorld(t, m, affProv("pa", key("k1", 1, 100), key("k2", 9, 1)), affProv("pb", key("kb", 9, 1)))
	w.e.now = time.Now
	w.must(conv(explicit))
	if w.reqs["pa"].Header.Get("Authorization") != "Bearer secret-k1" {
		t.Fatalf("setup pinned %v", w.reqs["pa"].Header)
	}
	return w
}

func (w *world) hold(keyID string) uint64 {
	w.e.mu.Lock()
	defer w.e.mu.Unlock()
	return w.e.take("pa", keyID, time.Hour)
}

func TestPinnedKeyIsWaitedFor(t *testing.T) {
	w := lockWorld(t)
	lease := w.hold("k1")
	go func() {
		time.Sleep(150 * time.Millisecond)
		w.e.release(lease)
	}()
	res := w.must(conv(explicit))
	if want(t, w, "aa"); res.Affinity != "hit" || w.reqs["pa"].Header.Get("Authorization") != "Bearer secret-k1" {
		t.Fatalf("label %q, did not wait for the pinned key", res.Affinity)
	}
}

func TestPinnedKeyStillBusyAfterWaitReroutes(t *testing.T) {
	w := lockWorld(t)
	w.hold("k1")
	start := time.Now()
	res := w.must(conv(explicit))
	if want(t, w, "aa"); res.Affinity != "break" || time.Since(start) < 900*time.Millisecond {
		t.Fatalf("label %q after %v", res.Affinity, time.Since(start))
	}
	if w.reqs["pa"].Header.Get("Authorization") != "Bearer secret-k2" {
		t.Fatalf("did not fall back to the sibling key: %v", w.reqs["pa"].Header)
	}
}

func TestPinnedKeyCoolingLongerThanWaitReroutesAtOnce(t *testing.T) {
	w := lockWorld(t)
	w.e.cool("k1", time.Minute)
	w.e.cool("k2", time.Minute)
	start := time.Now()
	res := w.must(conv(explicit))
	if want(t, w, "ab"); res.Affinity != "break" || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("label %q after %v", res.Affinity, time.Since(start))
	}
}

func TestNoWaitWithoutPin(t *testing.T) {
	w := lockWorld(t)
	w.hold("k1")
	w.e.cool("k2", time.Minute)
	start := time.Now()
	res := w.must(conv(`"session_id":"fresh",`))
	if want(t, w, "ab"); res.Affinity != "new" || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("label %q after %v", res.Affinity, time.Since(start))
	}
}

func TestPinnedBusyWithNoQueueAnswers429AtOnce(t *testing.T) {
	w := lockWorld(t)
	cfg := testCfg
	cfg.QueueWaitSeconds = 0
	w.e.settings = fakeSettings(cfg)
	w.hold("k1")
	for range 9 {
		w.hold("k2")
	}
	w.e.cool("kb", time.Minute)
	start := time.Now()
	_, err := w.ask("pk", conv(explicit))
	var re *Error
	if !errors.As(err, &re) || re.Status != http.StatusTooManyRequests || re.Code != "rate_limit_exceeded" || re.RetryAfter < 1 {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("waited %v", time.Since(start))
	}
}
