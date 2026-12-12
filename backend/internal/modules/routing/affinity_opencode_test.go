package routing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

// goWorld is one OpenCode Go provider with two keys under round robin.
func goWorld(t *testing.T, kind providers.Kind, affinitySeconds int) *world {
	t.Helper()
	m := model(virtualmodels.StrategyRoundRobin, []virtualmodels.Entry{ent("a", "pa", 1)})
	p := affProv("pa", key("k1", 9, 1), key("k2", 9, 1))
	p.BaseURL, p.Kind, p.CacheAffinitySeconds = "https://opencode.ai/inference/go/v1", kind, affinitySeconds
	w := newWorld(t, m, p)
	if kind == providers.KindAnthropic {
		w.handle["pa"] = claudeMessage(0)
	}
	return w
}

// sent is the key secret and session header of the latest upstream request.
func sent(w *world) (secret, session string) {
	r := w.reqs["pa"]
	if s := r.Header.Get("Authorization"); s != "" {
		secret = s
	} else {
		secret = r.Header.Get("X-Api-Key")
	}
	return secret, r.Header.Get("X-Opencode-Session")
}

func TestOpencodeConversationKeepsKeyAndSessionWhileRoundRobinSpreadsConversations(t *testing.T) {
	w := goWorld(t, providers.KindOpenAICompatible, 600)
	conv1, conv2 := conv(`"session_id":"c1",`), conv(`"session_id":"c2",`)
	w.must(conv1)
	k1, s1 := sent(w)
	w.must(conv2)
	k2, s2 := sent(w)
	w.must(conv1)
	k1b, s1b := sent(w)

	if k1 == k2 {
		t.Fatalf("round robin should rotate conversations across keys, both got %s", k1)
	}
	if k1 != k1b || s1 != s1b {
		t.Fatalf("conversation moved: %s/%s -> %s/%s", k1, s1, k1b, s1b)
	}
	sum := sha256.Sum256([]byte("pk|m|c1"))
	if s1 != hex.EncodeToString(sum[:]) || s1 == s2 {
		t.Fatalf("sessions %q %q", s1, s2)
	}
}

func TestOpencodeSessionHeaderPolicy(t *testing.T) {
	t.Run("client value is passed through once", func(t *testing.T) {
		w := goWorld(t, providers.KindOpenAICompatible, 600)
		w.must(conv(""), "X-Opencode-Session", "mine")
		if got := w.reqs["pa"].Header.Values("X-Opencode-Session"); len(got) != 1 || got[0] != "mine" {
			t.Fatalf("%v", got)
		}
	})
	t.Run("sent for the messages kind and with affinity off", func(t *testing.T) {
		w := goWorld(t, providers.KindAnthropic, 0)
		w.must(conv(""))
		if _, s := sent(w); len(s) != 64 {
			t.Fatalf("session %q", s)
		}
	})
	t.Run("random per request without a conversation", func(t *testing.T) {
		w := goWorld(t, providers.KindOpenAICompatible, 600)
		var body map[string]json.RawMessage
		_ = json.Unmarshal([]byte(conv("")), &body)
		seen := map[string]bool{}
		for range 2 {
			if _, err := w.e.Do(context.Background(), "m", http.Header{}, body); err != nil {
				t.Fatal(err)
			}
			_, s := sent(w)
			seen[s] = true
		}
		if len(seen) != 2 || seen[""] {
			t.Fatalf("sessions %v", seen)
		}
	})
	t.Run("other hosts get none", func(t *testing.T) {
		w := hostWorld(t, "https://opencode.ai.evil.test/v1", providers.KindOpenAICompatible)
		w.must(conv(""))
		if s := w.reqs["pa"].Header.Get("X-Opencode-Session"); s != "" {
			t.Fatalf("session %q", s)
		}
	})
}
