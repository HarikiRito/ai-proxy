package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
)

const (
	maxCooldown             = 24 * time.Hour
	defaultAnthropicVersion = "2023-06-01"
)

// call sends the request upstream and releases the lease unless a stream takes it over.
// A non-nil error means try the next target.
func (r *request) call(a attempt) (Result, error) {
	handedOff := false
	defer func() {
		if !handedOff {
			r.e.release(a.lease)
		}
	}()
	name := a.t.provider.Name
	secret, err := r.e.providers.Reveal(r.ctx, a.key.ID)
	if err != nil {
		r.e.log.Error("reveal provider key", "provider", name, "key", a.key.ID, "err", err)
		return Result{}, fmt.Errorf("provider %q: key unavailable", name)
	}
	req, err := r.upstreamRequest(a, secret)
	if err != nil {
		return Result{}, fmt.Errorf("provider %q: bad base URL", name)
	}
	resp, err := r.e.client.Do(req)
	if err != nil {
		r.e.log.Warn("upstream request failed", "provider", name, "err", err)
		return Result{}, fmt.Errorf("provider %q: request failed", name)
	}
	if r.stream && resp.StatusCode/100 == 2 {
		handedOff = true
		return r.adapt(a, r.meter(a, Result{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Stream: &liveBody{ReadCloser: resp.Body, r: r, lease: a.lease}}))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		r.e.log.Warn("upstream body read failed", "provider", name, "err", err)
		return Result{}, fmt.Errorf("provider %q: response interrupted", name)
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		d := r.cooldownFor(resp.Header.Get("Retry-After"))
		r.e.cool(a.key.ID, d)
		return Result{}, fmt.Errorf("provider %q: rate limited, key paused %ds", name, int(d.Seconds()))
	case resp.StatusCode >= http.StatusInternalServerError:
		return Result{}, fmt.Errorf("provider %q: upstream status %d", name, resp.StatusCode)
	}
	return r.adapt(a, r.meter(a, Result{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: data}))
}

// adapt answers a chat request served by a Claude target in chat completions format.
func (r *request) adapt(a attempt, res Result) (Result, error) {
	if r.pl.chat == nil || !claudeShaped(a.t.provider.Kind) {
		return res, nil
	}
	switch {
	case res.Stream != nil:
		res.Stream = newChatStream(res.Stream, r.e.now().Unix(), r.pl.chat.includeUsage)
	case res.Status/100 == 2:
		body, ok := chatReply(res.Body, r.e.now().Unix())
		if !ok {
			return Result{}, fmt.Errorf("provider %q: unreadable response", a.t.provider.Name)
		}
		res.Body = body
	default:
		res.Body = chatErrorFromBody(res.Status, res.Body)
	}
	res.ContentType = "application/json"
	if res.Stream != nil {
		res.ContentType = "text/event-stream"
	}
	return res, nil
}

// cooldownFor reads Retry-After (seconds or HTTP date), else the configured default.
func (r *request) cooldownFor(header string) time.Duration {
	d := time.Duration(r.cfg.DefaultCooldownSeconds) * time.Second
	if secs, err := strconv.Atoi(header); err == nil && secs > 0 {
		d = time.Duration(min(secs, int(maxCooldown/time.Second))) * time.Second
	} else if t, err := http.ParseTime(header); err == nil && t.After(r.e.now()) {
		d = t.Sub(r.e.now())
	}
	return min(d, maxCooldown)
}

// withModel re-encodes the body with only "model" replaced; every other value stays byte for byte.
func withModel(body map[string]json.RawMessage, model string) []byte {
	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(k)
		b.Write(name)
		b.WriteByte(':')
		if k == "model" {
			v, _ := json.Marshal(model)
			b.Write(v)
		} else {
			b.Write(body[k])
		}
	}
	b.WriteByte('}')
	return b.Bytes()
}

func (r *request) upstreamRequest(a attempt, secret string) (*http.Request, error) {
	p := a.t.provider
	body, contentType := r.body(a)
	req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, upstreamURL(p, r.pl), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	forwardHeaders(req.Header, r.hdr)
	r.setHintHeader(req.Header, a)
	req.Header.Set("Content-Type", contentType)
	setAuth(req.Header, p.Kind, secret)
	return req, nil
}

func setAuth(h http.Header, kind providers.Kind, secret string) {
	switch kind {
	case providers.KindOpenAICompatible:
		h.Set("Authorization", "Bearer "+secret)
	case providers.KindAnthropic:
		h.Set("X-Api-Key", secret)
		if h.Get("Anthropic-Version") == "" {
			h.Set("Anthropic-Version", defaultAnthropicVersion)
		}
	}
}

// upstreamURL joins base and path. A provider's override for the payload kind replaces the default path verbatim;
// otherwise Claude chat goes to claudePath and Claude-shaped bases may omit the /v1 prefix.
func upstreamURL(p providers.Provider, pl payload) string {
	base := strings.TrimRight(p.BaseURL, "/")
	if o := p.PathFor(pl.kind); o != "" {
		return base + o
	}
	path := pl.path
	if pl.chat != nil && claudeShaped(p.Kind) {
		path = claudePath
	}
	if claudeShaped(p.Kind) && !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base + path
}

// liveBody is a committed upstream stream; closing it frees the key lease and the request deadline.
type liveBody struct {
	io.ReadCloser
	r     *request
	lease uint64
	once  sync.Once
}

// Read reports the request's own ctx error, so callers can tell a deadline or client exit from an upstream break.
func (b *liveBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		if cerr := b.r.ctx.Err(); cerr != nil {
			err = ctxError(cerr)
		}
	}
	return n, err
}

func (b *liveBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() {
		b.r.cancel()
		b.r.e.release(b.lease)
	})
	return err
}
