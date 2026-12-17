package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

const (
	probeTimeout  = 15 * time.Second
	probeSnippet  = 500
	probePingBody = `{"state":"ping","questions":{"q":{"type":"noul","instructions":"Is this a test?"}}}`
)

// TestResult is the outcome of one probe request; OK means the upstream answered 2xx.
type TestResult struct {
	OK         bool
	Status     int
	StatusText string
	LatencyMs  int
	URL        string
	Snippet    string // the start of the answer, or the failure message
}

func probeError(msg string) error { return &providers.UserError{Msg: msg} }

// probePayload is the smallest real request of a model kind.
func probePayload(kind virtualmodels.Kind) (payload, error) {
	var body map[string]json.RawMessage
	switch kind {
	case virtualmodels.KindChat:
		body = map[string]json.RawMessage{"model": json.RawMessage(`""`), "messages": json.RawMessage(`[{"role":"user","content":"ping"}]`), "max_tokens": json.RawMessage("1")}
		return chatPayload(body), nil
	case virtualmodels.KindDecision:
		_ = json.Unmarshal([]byte(probePingBody), &body)
		body["model"] = json.RawMessage(`""`) // withModel only replaces a model key that exists
		return decisionPayload(body), nil
	}
	return payload{}, probeError("transcription test unsupported")
}

// TestModel sends one real request for a provider model with its first enabled key, outside routing:
// no pool, lease, pin or usage record. Upstream failures are reported in the result, not as errors.
func (e *Engine) TestModel(ctx context.Context, providerID, model string, kind virtualmodels.Kind) (TestResult, error) {
	pl, err := probePayload(kind)
	if err != nil {
		return TestResult{}, err
	}
	p, secret, err := e.probeTarget(ctx, providerID, pl)
	if err != nil {
		return TestResult{}, err
	}
	return e.probe(ctx, p, pl, model, secret), nil
}

// probeTarget loads the saved provider and the secret of its first enabled key.
func (e *Engine) probeTarget(ctx context.Context, providerID string, pl payload) (providers.Provider, string, error) {
	found, err := e.providers.ByIDs(ctx, []string{providerID})
	if err != nil {
		return providers.Provider{}, "", err
	}
	p, ok := found[providerID]
	if !ok {
		return providers.Provider{}, "", probeError("not found")
	}
	if !slices.Contains(pl.accepts, p.Kind) {
		return providers.Provider{}, "", probeError(string(pl.kind) + " models need an OpenAI-compatible provider")
	}
	keyID := ""
	for _, k := range p.Keys {
		if k.Enabled {
			keyID = k.ID
			break
		}
	}
	if keyID == "" {
		return providers.Provider{}, "", probeError("provider has no enabled key")
	}
	secret, err := e.providers.Reveal(ctx, keyID)
	return p, secret, err
}

// probeRequest is the upstream request of a probe, with dialect headers and auth.
func probeRequest(ctx context.Context, p providers.Provider, pl payload, model, secret string) (*http.Request, error) {
	body, contentType := pl.build(model, p.Kind)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL(p, pl), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if f, v, ok := dialectFor(p).Hint(""); ok && f.always && f.header != "" {
		req.Header.Set(f.header, v)
	}
	setAuth(req.Header, p.Kind, secret)
	return req, nil
}

func (e *Engine) probe(ctx context.Context, p providers.Provider, pl payload, model, secret string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	res := TestResult{URL: upstreamURL(p, pl)}
	fail := func(err error) TestResult {
		res.Snippet = scrub(err.Error(), secret)
		return res
	}
	req, err := probeRequest(ctx, p, pl, model, secret)
	if err != nil {
		return fail(err)
	}
	start := e.now()
	resp, err := e.client.Do(req)
	res.LatencyMs = int(e.now().Sub(start).Milliseconds())
	if err != nil {
		return fail(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4*probeSnippet))
	res.OK = resp.StatusCode/100 == 2
	res.Status = resp.StatusCode
	res.StatusText = http.StatusText(resp.StatusCode)
	res.Snippet = clip(scrub(string(data), secret), probeSnippet)
	return res
}

// scrub hides the key in text an upstream or the transport may echo back.
func scrub(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[redacted]")
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
