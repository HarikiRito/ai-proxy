package routing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

func provAt(kind providers.Kind, baseURL string) providers.Provider {
	return providers.Provider{Kind: kind, BaseURL: baseURL}
}

func TestDialectUsage(t *testing.T) {
	opencode := `{"usage":{"prompt_tokens":3556,"prompt_tokens_details":{"cached_tokens":3456},"opencode":{"tokens":{"input":100,"output":32,"reasoning":32,"cache_read":3456,"cache_write_5m":0,"cache_write_1h":0},"billing_source":"go","cost":0}}}`
	opencodeOnly := `{"usage":{"prompt_tokens":10,"opencode":{"tokens":{"cache_read":7,"cache_write_5m":2,"cache_write_1h":1}}}}`
	cases := []struct {
		name                         string
		p                            providers.Provider
		raw                          string
		in, out, read, write, _ int // write -1 = unknown
	}{
		{"generic", provAt(providers.KindOpenAICompatible, "https://x.test/v1"), `{"usage":{"prompt_tokens":9,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":4}}}`, 9, 2, 4, -1, 1},
		{"generic ignores deepseek spelling", provAt(providers.KindOpenAICompatible, "https://x.test/v1"), `{"usage":{"prompt_tokens":9,"prompt_cache_hit_tokens":4}}`, 9, 0, 0, -1, 1},
		{"openai", provAt(providers.KindOpenAICompatible, "https://api.openai.com/v1"), `{"usage":{"prompt_tokens":1200,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":1024}}}`, 1200, 5, 1024, -1, 1},
		{"deepseek", provAt(providers.KindOpenAICompatible, "https://api.deepseek.com"), `{"usage":{"prompt_tokens":100,"completion_tokens":3,"prompt_cache_hit_tokens":64,"prompt_cache_miss_tokens":36}}`, 100, 3, 64, -1, 1},
		{"opencode go", provAt(providers.KindOpenAICompatible, "https://opencode.ai/inference/go/v1"), opencode, 3556, 0, 3456, 0, 1},
		{"opencode go fallback", provAt(providers.KindOpenAICompatible, "https://opencode.ai/inference/go/v1"), opencodeOnly, 10, 0, 7, 3, 1},
		{"anthropic", provAt(providers.KindAnthropic, "https://api.anthropic.com"), `{"usage":{"input_tokens":3,"output_tokens":4,"cache_read_input_tokens":10,"cache_creation_input_tokens":6}}`, 19, 4, 10, 6, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := dialectFor(tc.p)
			stream := tc.raw
			if tc.p.Kind == providers.KindAnthropic {
				stream = `{"type":"message_start","message":` + tc.raw + `}`
			}
			for how, got := range map[string]func() (Usage, bool){
				"buffered": func() (Usage, bool) { return d.Usage([]byte(tc.raw)) },
				"stream":   func() (Usage, bool) { return d.StreamUsage([]byte(stream)) },
			} {
				u, ok := got()
				if !ok || *u.In != tc.in || *u.CacheRead != tc.read || !sameWrite(u.CacheCreation, tc.write) {
					t.Fatalf("%s: %+v ok=%v", how, u, ok)
				}
			}
		})
	}
	if _, ok := dialectFor(provAt(providers.KindOpenAICompatible, "https://x.test")).Usage([]byte(`{"usage":null}`)); ok {
		t.Fatal("null usage counted")
	}
}

func sameWrite(got *int, want int) bool {
	if want < 0 {
		return got == nil
	}
	return got != nil && *got == want
}

func TestDialectHint(t *testing.T) {
	cases := []struct {
		p      providers.Provider
		field  hintField
		hinted bool
	}{
		{provAt(providers.KindOpenAICompatible, "https://x.test"), hintField{}, false},
		{provAt(providers.KindOpenAICompatible, "https://api.openai.com/v1"), hintField{body: "prompt_cache_key"}, true},
		{provAt(providers.KindOpenAICompatible, "https://openrouter.ai/api/v1"), hintField{body: "session_id"}, true},
		{provAt(providers.KindOpenAICompatible, "https://api.fireworks.ai/inference/v1"), hintField{header: "X-Session-Affinity"}, true},
		{provAt(providers.KindOpenAICompatible, "https://opencode.ai/inference/go/v1"), hintField{header: "X-Opencode-Session", always: true}, true},
		{provAt(providers.KindAnthropic, "https://opencode.ai/inference/go/v1"), hintField{header: "X-Opencode-Session", always: true}, true},
		{provAt(providers.KindAnthropic, "https://api.anthropic.com"), hintField{}, false},
		{provAt(providers.KindOpenAICompatible, "https://opencode.ai.evil.test/v1"), hintField{}, false},
	}
	for _, tc := range cases {
		f, v, ok := dialectFor(tc.p).Hint("conv")
		if ok != tc.hinted || f != tc.field || (ok && v != "conv") {
			t.Errorf("%s: %+v %q %v", tc.p.BaseURL, f, v, ok)
		}
	}
	if _, v, _ := dialectFor(cases[4].p).Hint(""); len(v) != 36 {
		t.Fatalf("no conversation should get a random session, got %q", v)
	}
}

func TestOpencodeSessionStableWhenModelAffinityOff(t *testing.T) {
	w := goWorld(t, providers.KindOpenAICompatible, 600)
	w.e.models = fakeModels(virtualmodels.Model{
		Name: "m", Kind: virtualmodels.KindChat, Strategy: virtualmodels.StrategyRoundRobin,
		Tiers: []virtualmodels.Tier{{Entries: []virtualmodels.Entry{ent("a", "pa", 1)}}},
	})
	w.must(conv(explicit))
	_, first := sent(w)
	w.must(conv(explicit))
	_, second := sent(w)
	if len(first) != 64 || first != second || w.pins() != 0 {
		t.Fatalf("sessions %q %q pins %d", first, second, w.pins())
	}
}

const (
	usageChunk = "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":9,\"prompt_tokens_details\":{\"cached_tokens\":4}}}\n\n"
	deltaChunk = "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}],\"usage\":null}\n\n"
	doneChunk  = "data: [DONE]\n\n"
)

// streamOut sends a streaming chat body and returns what the client reads.
func streamOut(t *testing.T, w *world, body string) string {
	t.Helper()
	var in map[string]json.RawMessage
	_ = json.Unmarshal([]byte(body), &in)
	res, err := w.e.Stream(WithAffinity(context.Background(), "pk"), "m", http.Header{}, in)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(res.Stream)
	_ = res.Stream.Close()
	return string(out)
}

func TestStreamUsageIsRequestedButNotLeaked(t *testing.T) {
	const messages = `"messages":[{"role":"user","content":"hi  there"}]`
	t.Run("client did not ask", func(t *testing.T) {
		w := twoRoundRobin(t)
		w.handle["pa"] = stream(deltaChunk, usageChunk, doneChunk)
		out := streamOut(t, w, `{"model":"m","stream":true,`+messages+`}`)
		var sent map[string]json.RawMessage
		_ = json.Unmarshal([]byte(w.bodies["pa"]), &sent)
		if string(sent["stream_options"]) != `{"include_usage":true}` || string(sent["messages"]) != `[{"role":"user","content":"hi  there"}]` {
			t.Fatalf("upstream body %s", w.bodies["pa"])
		}
		if out != deltaChunk+doneChunk {
			t.Fatalf("client saw %q", out)
		}
	})
	t.Run("other stream options are kept", func(t *testing.T) {
		w := twoRoundRobin(t)
		streamOut(t, w, `{"model":"m","stream":true,"stream_options":{"x":1,"include_usage":false},`+messages+`}`)
		if !strings.Contains(w.bodies["pa"], `"stream_options":{"include_usage":true,"x":1}`) {
			t.Fatalf("upstream body %s", w.bodies["pa"])
		}
	})
	t.Run("client asked", func(t *testing.T) {
		w := twoRoundRobin(t)
		w.handle["pa"] = stream(deltaChunk, usageChunk, doneChunk)
		out := streamOut(t, w, `{"model":"m","stream":true,"stream_options":{"include_usage":true},`+messages+`}`)
		if out != deltaChunk+usageChunk+doneChunk || !strings.Contains(w.bodies["pa"], `"stream_options":{"include_usage":true}`) {
			t.Fatalf("client saw %q", out)
		}
	})
	t.Run("buffered requests are untouched", func(t *testing.T) {
		w := twoRoundRobin(t)
		w.must(conv(""))
		if strings.Contains(w.bodies["pa"], "stream_options") {
			t.Fatalf("upstream body %s", w.bodies["pa"])
		}
	})
}

func TestStreamCacheHitKeepsPinAlive(t *testing.T) {
	w := twoRoundRobin(t)
	w.handle["pa"] = stream(deltaChunk, usageChunk, doneChunk)
	body := `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	streamOut(t, w, body)
	w.clk.advance(500e9)
	streamOut(t, w, body)
	w.clk.advance(500e9)
	if res := w.must(body); res.Affinity != "hit" {
		t.Fatalf("label %q", res.Affinity)
	}
}
