package routing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

func TestUpstreamURLOverridePerKind(t *testing.T) {
	p := providers.Provider{
		BaseURL: "https://x.test/base/", Kind: providers.KindOpenAICompatible,
		Paths: []providers.Path{{Kind: virtualmodels.KindDecision, Path: "/openai/v1/decisions"}},
	}
	for _, c := range []struct {
		pl   payload
		want string
	}{
		{chatPayload(nil), "https://x.test/base/chat/completions"},
		{decisionPayload(nil), "https://x.test/base/openai/v1/decisions"},
		{formPayload(nil), "https://x.test/base/audio/transcriptions"},
	} {
		if got := upstreamURL(p, c.pl); got != c.want {
			t.Errorf("%s: %s, want %s", c.pl.kind, got, c.want)
		}
	}
}

func TestUpstreamURLClaudeOverrideSkipsV1(t *testing.T) {
	body := map[string]json.RawMessage{"messages": json.RawMessage(`[{"role":"user","content":"x"}]`)}
	p := providers.Provider{BaseURL: "https://x.test", Kind: providers.KindAnthropic}
	if got := upstreamURL(p, chatPayload(body)); got != "https://x.test/v1/messages" {
		t.Fatalf("default: %s", got)
	}
	p.Paths = []providers.Path{{Kind: virtualmodels.KindChat, Path: "/custom/messages"}}
	if got := upstreamURL(p, chatPayload(body)); got != "https://x.test/custom/messages" {
		t.Fatalf("override: %s", got)
	}
}

type seen struct {
	mu   sync.Mutex
	path string
	hdr  http.Header
	body string
}

// probeEngine serves one provider backed by an httptest upstream that answers status and body, echoing nothing.
func probeEngine(t *testing.T, p providers.Provider, status int, answer string) (*Engine, *seen) {
	t.Helper()
	got := &seen{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.mu.Lock()
		got.path, got.hdr, got.body = r.URL.Path, r.Header.Clone(), string(b)
		got.mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, strings.ReplaceAll(answer, "{auth}", r.Header.Get("Authorization")))
	}))
	t.Cleanup(up.Close)
	p.ID, p.BaseURL = "p1", up.URL
	return New(Deps{Providers: fakeProviders{"p1": p}}), got
}

func openAIProvider(keys ...providers.Key) providers.Provider {
	return providers.Provider{Name: "p", Kind: providers.KindOpenAICompatible, Enabled: true, Keys: keys}
}

func TestTestModelReportsSuccess(t *testing.T) {
	e, got := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 200, `{"ok":true}`)
	res, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || !res.OK || res.Status != 200 || res.StatusText != "OK" || res.Snippet != `{"ok":true}` || !strings.HasSuffix(res.URL, "/chat/completions") {
		t.Fatalf("%+v %v", res, err)
	}
	if got.hdr.Get("Authorization") != "Bearer secret-k1" || !strings.Contains(got.body, `"max_tokens":1`) || !strings.Contains(got.body, `"model":"m"`) {
		t.Fatalf("%v %s", got.hdr, got.body)
	}
}

func TestTestModelReportsUpstreamErrorStatus(t *testing.T) {
	e, _ := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 401, `{"error":"bad key"}`)
	res, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || res.OK || res.Status != 401 || !strings.Contains(res.Snippet, "bad key") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestTestModelUsesFirstEnabledKeyAndErrorsWithoutOne(t *testing.T) {
	e, got := probeEngine(t, openAIProvider(providers.Key{ID: "off"}, providers.Key{ID: "on", Enabled: true}), 200, `{}`)
	if _, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat); err != nil || got.hdr.Get("Authorization") != "Bearer secret-on" {
		t.Fatalf("%v %v", err, got.hdr)
	}
	e, _ = probeEngine(t, openAIProvider(providers.Key{ID: "off"}), 200, `{}`)
	if _, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat); err == nil || !strings.Contains(err.Error(), "no enabled key") {
		t.Fatalf("%v", err)
	}
}

func TestTestModelAppliesPathOverrideAndDecisionBody(t *testing.T) {
	p := openAIProvider(providers.Key{ID: "k1", Enabled: true})
	p.Paths = []providers.Path{{Kind: virtualmodels.KindDecision, Path: "/openai/v1/decisions"}}
	e, got := probeEngine(t, p, 200, `{}`)
	res, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindDecision)
	if err != nil || !res.OK || got.path != "/openai/v1/decisions" || !strings.Contains(got.body, `"state":"ping"`) {
		t.Fatalf("%+v %v %s %s", res, err, got.path, got.body)
	}
	if _, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat); err != nil || got.path != "/chat/completions" {
		t.Fatalf("chat keeps the default: %v %s", err, got.path)
	}
}

func TestTestModelTranscriptionUnsupported(t *testing.T) {
	e, _ := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 200, `{}`)
	if _, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindTranscription); err == nil || !strings.Contains(err.Error(), "transcription test unsupported") {
		t.Fatalf("%v", err)
	}
}

func TestTestModelNeverReturnsKey(t *testing.T) {
	e, _ := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 400, `echo {auth}`)
	res, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || strings.Contains(res.Snippet, "secret-k1") || !strings.Contains(res.Snippet, "[redacted]") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestTestModelNetworkFailureIsAResult(t *testing.T) {
	e, _ := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 200, `{}`)
	p := e.providers.(fakeProviders)["p1"]
	p.BaseURL = "http://127.0.0.1:1"
	e.providers.(fakeProviders)["p1"] = p
	res, err := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if err != nil || res.OK || res.Snippet == "" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestTestModelSnippetIsCapped(t *testing.T) {
	e, _ := probeEngine(t, openAIProvider(providers.Key{ID: "k1", Enabled: true}), 200, strings.Repeat("x", 5000))
	res, _ := e.TestModel(context.Background(), "p1", "m", virtualmodels.KindChat)
	if len(res.Snippet) != 500 {
		t.Fatalf("%d", len(res.Snippet))
	}
}
