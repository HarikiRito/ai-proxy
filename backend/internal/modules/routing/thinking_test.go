package routing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

func lv(level, params string) providers.ThinkingLevel {
	return providers.ThinkingLevel{Level: level, Params: params}
}

// deepseekMap is the none/low/high/max preset: none disables thinking, the rest set reasoning_effort.
var deepseekMap = []providers.ThinkingLevel{
	lv("none", `{"thinking":{"type":"disabled"}}`),
	lv("low", `{"reasoning_effort":"low"}`),
	lv("high", `{"reasoning_effort":"high"}`),
	lv("max", `{"reasoning_effort":"max"}`),
}

// thinkRequest sends clientFields merged into the chat body to entries a (provider pa, map ma) and b (pb, mb).
func thinkRequest(t *testing.T, pinned, clientFields string, ma, mb []providers.ThinkingLevel) *request {
	t.Helper()
	pa, pb := prov("pa", key("ka", 1, 1)), prov("pb", key("kb", 1, 1))
	pa.Models = []providers.Model{{ID: "a", Kind: virtualmodels.KindChat, Thinking: ma}}
	pb.Models = []providers.Model{{ID: "b", Kind: virtualmodels.KindChat, Thinking: mb}}
	m := model(virtualmodels.StrategyRoundRobin, []virtualmodels.Entry{ent("a", "pa", 1)}, []virtualmodels.Entry{ent("b", "pb", 1)})
	m.Thinking = pinned
	_, r, _ := setup(t, m, pa, pb)
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]`+clientFields+`}`), &body); err != nil {
		t.Fatal(err)
	}
	r.pl = chatPayload(body)
	return r
}

// thinkBody is sentBody across all tiers.
func thinkBody(r *request, entryID string) string {
	for _, tr := range r.chain {
		for _, tg := range tr.targets {
			if tg.entry.ID == entryID {
				out, _ := r.body(attempt{t: tg})
				return string(out)
			}
		}
	}
	return ""
}

func thinkSent(t *testing.T, r *request, entryID string) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(thinkBody(r, entryID)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestThinkingMapsClientLevelToSupportedLevel(t *testing.T) {
	for _, tc := range []struct{ name, client, want string }{
		{"exact low", `,"reasoning_effort":"low"`, `{"reasoning_effort":"low"}`},
		{"case insensitive", `,"reasoning_effort":"HIGH"`, `{"reasoning_effort":"high"}`},
		{"medium rounds up to high", `,"reasoning_effort":"medium"`, `{"reasoning_effort":"high"}`},
		{"minimal rounds up to low", `,"reasoning_effort":"minimal"`, `{"reasoning_effort":"low"}`},
		{"xhigh rounds up to max", `,"reasoning_effort":"xhigh"`, `{"reasoning_effort":"max"}`},
		{"none", `,"reasoning_effort":"none"`, `{"thinking":{"type":"disabled"}}`},
		{"nested effort wins", `,"reasoning_effort":"low","reasoning":{"effort":"max"}`, `{"reasoning_effort":"max"}`},
		{"disabled thinking wins", `,"reasoning_effort":"max","thinking":{"type":"disabled"}`, `{"thinking":{"type":"disabled"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := thinkSent(t, thinkRequest(t, "", tc.client, deepseekMap, nil), "a")
			var want map[string]json.RawMessage
			_ = json.Unmarshal([]byte(tc.want), &want)
			for _, k := range thinkingFields {
				if string(got[k]) != string(want[k]) {
					t.Errorf("%s: got %s want %s", k, got[k], want[k])
				}
			}
			if _, ok := got["messages"]; !ok {
				t.Error("messages lost")
			}
		})
	}
}

func TestThinkingUnsupportedNoneUsesWeakest(t *testing.T) {
	m := deepseekMap[1:]
	got := thinkSent(t, thinkRequest(t, "", `,"thinking":{"type":"disabled"}`, m, nil), "a")
	if string(got["reasoning_effort"]) != `"low"` || got["thinking"] != nil {
		t.Fatalf("got %s", got)
	}
}

func TestThinkingEnabledWithoutLevelStripsFieldsOnly(t *testing.T) {
	got := thinkSent(t, thinkRequest(t, "", `,"thinking":{"type":"enabled"}`, deepseekMap, nil), "a")
	if got["thinking"] != nil || got["reasoning_effort"] != nil {
		t.Fatalf("got %s", got)
	}
}

func TestThinkingPassthroughWithoutMapOrClientRequest(t *testing.T) {
	client := `,"reasoning_effort":"medium","thinking":{"type":"enabled"}`
	r := thinkRequest(t, "", client, deepseekMap, nil)
	if got, want := thinkBody(r, "b"), string(withModel(r.pl.body, "b")); got != want {
		t.Fatalf("no map must pass through\ngot %s\nwant %s", got, want)
	}
	r = thinkRequest(t, "", "", deepseekMap, nil)
	if got, want := sentBody(r, "a"), string(withModel(r.pl.body, "a")); got != want {
		t.Fatalf("no client fields must stay untouched\ngot %s\nwant %s", got, want)
	}
}

func TestThinkingPinnedOverridesClient(t *testing.T) {
	got := thinkSent(t, thinkRequest(t, "none", `,"reasoning_effort":"max"`, deepseekMap, nil), "a")
	if got["reasoning_effort"] != nil || string(got["thinking"]) != `{"type":"disabled"}` {
		t.Fatalf("got %s", got)
	}
	got = thinkSent(t, thinkRequest(t, "low", "", deepseekMap, nil), "a")
	if string(got["reasoning_effort"]) != `"low"` {
		t.Fatalf("pin with no client fields: %s", got)
	}
}

func TestThinkingPinnedWithoutMapStripsClientFields(t *testing.T) {
	got := thinkSent(t, thinkRequest(t, "high", `,"reasoning_effort":"low","reasoning":{"effort":"low"},"thinking":{"type":"enabled"},"top_p":1`, nil, nil), "b")
	for _, k := range thinkingFields {
		if got[k] != nil {
			t.Errorf("%s kept", k)
		}
	}
	if got["top_p"] == nil {
		t.Error("unrelated field lost")
	}
}

func TestThinkingPinnedResolvesPerTargetMap(t *testing.T) {
	mb := []providers.ThinkingLevel{lv("low", `{"effort":"l"}`), lv("medium", `{"effort":"m"}`)}
	r := thinkRequest(t, "high", "", deepseekMap, mb)
	if got := thinkSent(t, r, "a"); string(got["reasoning_effort"]) != `"high"` {
		t.Fatalf("a: %s", got)
	}
	if got := thinkSent(t, r, "b"); string(got["effort"]) != `"m"` || got["reasoning_effort"] != nil {
		t.Fatalf("b: %s", got)
	}
}

func TestThinkingLeavesClaudeTargetsAlone(t *testing.T) {
	r := thinkRequest(t, "high", `,"reasoning_effort":"low"`, deepseekMap, nil)
	r.chain[0].targets[0].provider.Kind = providers.KindAnthropic
	if p := r.thinking(attempt{t: r.chain[0].targets[0]}); p.active() {
		t.Fatalf("claude target must not be touched: %+v", p)
	}
}

func TestThinkingDoesNotMutateSharedBody(t *testing.T) {
	r := thinkRequest(t, "", `,"reasoning_effort":"low"`, deepseekMap, nil)
	_ = sentBody(r, "a")
	if !strings.Contains(string(r.pl.body["reasoning_effort"]), "low") || r.pl.body["thinking"] != nil {
		t.Fatalf("client body mutated: %s", r.pl.body)
	}
}
