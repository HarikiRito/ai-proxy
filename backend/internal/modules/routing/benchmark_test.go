package routing

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

func chunk(text string) string {
	return fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", text)
}

// benchEngine serves one provider from h; the clock moves 100ms on every read, so rates are exact.
func benchEngine(t *testing.T, p providers.Provider, h http.HandlerFunc) *Engine {
	t.Helper()
	up := httptest.NewServer(h)
	t.Cleanup(up.Close)
	p.ID, p.BaseURL = "p1", up.URL
	at := time.Unix(1_000_000, 0)
	return New(Deps{Providers: fakeProviders{"p1": p}, Now: func() time.Time {
		at = at.Add(100 * time.Millisecond)
		return at
	}})
}

func streamOf(events ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		for _, ev := range events {
			_, _ = w.Write([]byte(ev))
		}
	}
}

func elevenChunks() []string {
	var evs []string
	for range 11 {
		evs = append(evs, chunk("one, "))
	}
	return evs
}

func benchKey() providers.Provider { return openAIProvider(providers.Key{ID: "k1", Enabled: true}) }

func TestBenchmarkUsesUpstreamUsage(t *testing.T) {
	evs := append(elevenChunks(), "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":9,\"completion_tokens\":22}}\n\n", "data: [DONE]\n\n")
	e := benchEngine(t, benchKey(), streamOf(evs...))
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Approx || res.Tokens != 22 || res.TTFTMs != 100 || res.DurationMs != 1000 || res.TokensPerSec != 22 {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.HasPrefix(res.Snippet, "one, one, ") {
		t.Fatalf("%q", res.Snippet)
	}
}

func TestBenchmarkCountsChunksWithoutUsage(t *testing.T) {
	e := benchEngine(t, benchKey(), streamOf(elevenChunks()...))
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || !res.Approx || res.Tokens != 11 || res.TokensPerSec != 11 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkAnthropicStream(t *testing.T) {
	p := providers.Provider{Name: "c", Kind: providers.KindAnthropic, Enabled: true, Keys: []providers.Key{{ID: "k1", Enabled: true}}}
	var evs []string
	evs = append(evs, "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\n\n")
	for range 4 {
		evs = append(evs, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"x\"}}\n\n")
	}
	evs = append(evs, "data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":4}}\n\n")
	e := benchEngine(t, p, streamOf(evs...))
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Approx || res.Tokens != 4 || !strings.HasSuffix(res.URL, "/v1/messages") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkDeadlineStopsUpstream(t *testing.T) {
	stopped := make(chan struct{})
	e := benchEngine(t, benchKey(), func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		for r.Context().Err() == nil {
			_, _ = w.Write([]byte(chunk("x")))
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Millisecond)
		}
	})
	e.benchWindow = 150 * time.Millisecond
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Tokens < 2 {
		t.Fatalf("%+v %v", res, err)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream still streaming")
	}
}

func TestBenchmarkFirstTokenTimeout(t *testing.T) {
	e := benchEngine(t, benchKey(), func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // lets the server notice the client leaving
		<-r.Context().Done()
	})
	e.benchFirstTimeout = 100 * time.Millisecond
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || res.OK || !strings.HasPrefix(res.Snippet, "no token within") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkUpstreamErrorNeverLeaksKey(t *testing.T) {
	e := benchEngine(t, benchKey(), func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte("bad " + r.Header.Get("Authorization")))
	})
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || res.OK || !strings.Contains(res.Snippet, "bad") || strings.Contains(res.Snippet, "secret-k1") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkRejectsNonChatAndMissingKey(t *testing.T) {
	e := benchEngine(t, benchKey(), streamOf())
	if _, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindDecision); err == nil || !strings.Contains(err.Error(), "chat only") {
		t.Fatalf("%v", err)
	}
	e = benchEngine(t, openAIProvider(providers.Key{ID: "off"}), streamOf())
	if _, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat); err == nil || !strings.Contains(err.Error(), "no enabled key") {
		t.Fatalf("%v", err)
	}
}

func TestBenchmarkSendsStreamingRequestToOverridePath(t *testing.T) {
	p := benchKey()
	p.Paths = []providers.Path{{Kind: virtualmodels.KindChat, Path: "/custom/chat"}}
	var path, body string
	e := benchEngine(t, p, func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 4096)
		n, _ := r.Body.Read(b)
		path, body = r.URL.Path, string(b[:n])
		_, _ = w.Write([]byte(chunk("a") + chunk("b")))
	})
	if _, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat); err != nil {
		t.Fatal(err)
	}
	if path != "/custom/chat" || !strings.Contains(body, `"stream":true`) || !strings.Contains(body, `"include_usage":true`) || !strings.Contains(body, `"model":"m"`) {
		t.Fatalf("%s %s", path, body)
	}
}

func TestBenchmarkSlowFirstTokenKeepsWindow(t *testing.T) {
	e := benchEngine(t, benchKey(), func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // longer than the window
		for r.Context().Err() == nil {
			_, _ = w.Write([]byte(chunk("x")))
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Millisecond)
		}
	})
	e.benchWindow = 100 * time.Millisecond
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Tokens < 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkCountsReasoningDeltas(t *testing.T) {
	think := func(k, text string) string {
		return fmt.Sprintf("data: {\"choices\":[{\"delta\":{%q:%q}}]}\n\n", k, text)
	}
	e := benchEngine(t, benchKey(), streamOf(think("reasoning_content", "hm "), think("reasoning", "ok "), "data: [DONE]\n\n"))
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Tokens != 2 || res.TTFTMs != 100 || res.Snippet != "hm ok " {
		t.Fatalf("%+v %v", res, err)
	}
	e = benchEngine(t, benchKey(), streamOf(think("reasoning_content", "hm "), chunk("answer"), "data: [DONE]\n\n"))
	res, err = e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Tokens != 2 || res.Snippet != "answer" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBenchmarkAnthropicThinkingCounts(t *testing.T) {
	p := providers.Provider{Name: "c", Kind: providers.KindAnthropic, Enabled: true, Keys: []providers.Key{{ID: "k1", Enabled: true}}}
	ev := func(typ, field, text string) string {
		return fmt.Sprintf("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":%q,%q:%q}}\n\n", typ, field, text)
	}
	e := benchEngine(t, p, streamOf(ev("thinking_delta", "thinking", "hm"), ev("thinking_delta", "thinking", "m")))
	res, err := e.BenchmarkModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Tokens != 2 || res.Snippet != "hmm" {
		t.Fatalf("%+v %v", res, err)
	}
}
