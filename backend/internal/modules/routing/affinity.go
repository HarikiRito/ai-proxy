package routing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
)

const (
	maxExplicitID = 256
	oneHourLife   = time.Hour
)

type affinityCtx struct{}

// WithAffinity scopes cache-affinity pins to one proxy key; without it a request is never pinned.
func WithAffinity(ctx context.Context, proxyKeyID string) context.Context {
	return context.WithValue(ctx, affinityCtx{}, proxyKeyID)
}

// affinity is one request's view of its conversation pin.
type affinity struct {
	key      string
	explicit bool // the client named the conversation
	hinted   bool // the client already sent a cache hint
	oneHour  bool
	start    *pin // pin found when the request arrived
	live     *pin // start until its target fails
	// A pin older than its provider's lifetime is stale: the cache is probably gone, so it only softly prefers its target.
	stale     bool
	freshTill time.Time // end of the strict lock of a fresh pin
}

func (e *Engine) newAffinity(ctx context.Context, model string, hdr http.Header, pl payload) *affinity {
	scope, ok := ctx.Value(affinityCtx{}).(string)
	if !ok || scope == "" {
		return nil
	}
	body := pl.body
	id := pl.shape.explicitID(hdr, body)
	explicit := id != ""
	if !explicit {
		if id, ok = pl.shape.opening(body); !ok {
			return nil
		}
	}
	a := &affinity{key: scope + "|" + model + "|" + id, explicit: explicit, hinted: hasHint(hdr, body), oneHour: pl.shape.oneHour(body)}
	if p, found := e.pins.get(a.key); found {
		a.start, a.live = &p, &p
	}
	return a
}

// chatExplicitID is the client's own conversation id: body session_id, header x-session-id, body prompt_cache_key.
func chatExplicitID(hdr http.Header, body map[string]json.RawMessage) string {
	var id string
	_ = json.Unmarshal(body["session_id"], &id)
	if id == "" {
		id = hdr.Get("X-Session-Id")
	}
	if id == "" {
		_ = json.Unmarshal(body["prompt_cache_key"], &id)
	}
	return truncateID(id)
}

func truncateID(id string) string {
	if utf8.RuneCountInString(id) > maxExplicitID {
		id = string([]rune(id)[:maxExplicitID])
	}
	return id
}

func hasHint(hdr http.Header, body map[string]json.RawMessage) bool {
	return hdr.Get("X-Session-Id") != "" || present(body["session_id"]) || present(body["prompt_cache_key"])
}

// openingHash identifies a conversation by its first system prompt and first non-system message.
func openingHash(body map[string]json.RawMessage) (string, bool) {
	var msgs []chatTurn
	if json.Unmarshal(body["messages"], &msgs) != nil {
		return "", false
	}
	h, sawSystem := sha256.New(), false
	for _, m := range msgs {
		if m.Role == "system" || m.Role == "developer" {
			if !sawSystem {
				h.Write([]byte(m.systemText()))
				sawSystem = true
			}
			continue
		}
		var content bytes.Buffer
		if json.Compact(&content, m.Content) != nil {
			content.Reset()
			content.Write(m.Content)
		}
		h.Write([]byte("\x00" + m.Role + "\x00"))
		h.Write(content.Bytes())
		return hex.EncodeToString(h.Sum(nil)), true
	}
	return "", false
}

func (m chatTurn) systemText() string {
	blocks, ok := m.blocks()
	if !ok {
		return string(m.Content)
	}
	var parts []string
	for _, b := range blocks {
		if b.Text != nil {
			parts = append(parts, *b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// lifetime is how long a pin on this provider lasts; 0 = no pinning there.
func (a *affinity) lifetime(p providers.Provider) time.Duration {
	d := time.Duration(p.CacheAffinitySeconds) * time.Second
	if d > 0 && a.oneHour {
		d = max(d, oneHourLife)
	}
	return d
}

// judge decides, from the pin's age and the provider's lifetime, whether the pin is fresh or stale.
// A pin whose target left the chain stays fresh: it is a break, not a new conversation.
func (a *affinity) judge(chain []tier, now time.Time) {
	if a.start == nil {
		return
	}
	for _, t := range chain {
		for _, tg := range t.targets {
			if tg.entry.ID == a.start.entryID {
				a.freshTill = a.start.lastUsed.Add(a.lifetime(tg.provider))
				a.stale = !now.Before(a.freshTill)
				return
			}
		}
	}
}

// label tells how the serving target relates to the pin seen on arrival.
func (a *affinity) label(t attempt) string {
	switch {
	case a.start == nil, a.stale && !a.start.is(t):
		return "new"
	case a.start.is(t):
		return "hit"
	}
	return "break"
}

// served finishes a delivered upstream answer: labels it and updates the pin.
func (r *request) served(a attempt, res Result) Result {
	af := r.aff
	if af == nil {
		return res
	}
	res.Affinity = af.label(a)
	repin := func() { r.repin(a) }
	switch {
	case res.Status/100 != 2:
	case af.explicit, af.live == nil, !af.live.is(a):
		repin() // an implicit conversation is pinned on its first 2xx; later hits refresh the pin only when cached
	case res.Stream == nil:
		if res.Meta.Usage != nil && res.Meta.Usage.cacheHit() {
			repin()
		}
	default:
		r.onCache = repin
	}
	return res
}

func (r *request) repin(a attempt) {
	if d := r.aff.lifetime(a.t.provider); d > 0 {
		r.e.pins.set(r.aff.key, pin{entryID: a.t.entry.ID, keyID: a.key.ID, lastUsed: r.e.now()})
	}
}

// failed drops the pin when its own target failed; a client exit says nothing about the target.
func (r *request) failed(a attempt) {
	af := r.aff
	if af == nil || af.live == nil || !af.live.is(a) {
		return
	}
	if err := r.ctx.Err(); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return
	}
	r.e.pins.drop(af.key, *af.live)
	af.live = nil
}

// pickPinned leases the pinned key of the pinned entry when it has room. When it has not, the conversation waits for it
// (see holdPin, out.hold) before using another key of the entry. A stale pin never locks: see preferStale.
// The caller holds e.mu.
func (r *request) pickPinned(now time.Time, out *outlook) (attempt, bool) {
	p := r.aff.live
	if p == nil || r.aff.stale {
		return attempt{}, false
	}
	var sibling *candidate
	for _, t := range r.chain {
		for _, c := range r.candidates(t, now, out) {
			if c.t.entry.ID != p.entryID || r.aff.lifetime(c.t.provider) == 0 {
				continue
			}
			if i := slices.IndexFunc(c.keys, func(k providers.Key) bool { return k.ID == p.keyID }); i >= 0 {
				return attempt{lease: r.e.take(c.t.provider.ID, c.keys[i].ID, r.ttl), key: c.keys[i], t: c.t}, true
			}
			sibling = &c
		}
	}
	if r.holdPin(now, out) {
		out.hold = true
		return attempt{}, false
	}
	if sibling == nil {
		return attempt{}, false
	}
	k := r.e.chooseKey(sibling.keys)
	return attempt{lease: r.e.take(sibling.t.provider.ID, k.ID, r.ttl), key: k, t: sibling.t}, true
}

// preferStale picks the stale pin's target out of a tier's candidates when it has room now. Tier order still
// decides the tier: a stale pin is only a tie-break inside the first tier with room, so it never costs the cheaper tier.
func (r *request) preferStale(cands []candidate) (candidate, providers.Key, bool) {
	if r.aff == nil || r.aff.live == nil || !r.aff.stale {
		return candidate{}, providers.Key{}, false
	}
	p := r.aff.live
	for _, c := range cands {
		if i := slices.IndexFunc(c.keys, func(k providers.Key) bool { return k.ID == p.keyID }); c.t.entry.ID == p.entryID && i >= 0 {
			return c, c.keys[i], true
		}
	}
	return candidate{}, providers.Key{}, false
}

// holdPin reports whether to keep waiting for the pinned key: it is enabled, busy or cooling shorter than the
// remaining wait, and the wait (the queue budget, capped by the pin's remaining freshness) is not spent.
func (r *request) holdPin(now time.Time, out *outlook) bool {
	p := r.aff.live
	if r.pinUntil.IsZero() {
		r.pinUntil = now.Add(min(time.Duration(r.cfg.QueueWaitSeconds)*time.Second, r.aff.freshTill.Sub(now)))
	}
	left := r.pinUntil.Sub(now)
	k, ok := r.pinnedKey(p)
	if left <= 0 || !ok {
		return false
	}
	if until, cooling := r.e.cooldown[k.ID]; cooling && until.Sub(now) > left {
		return false
	}
	out.untried = true
	out.noteCooldown(left)
	return true
}

// pinnedKey finds the pinned key if it can still serve this request.
func (r *request) pinnedKey(p *pin) (providers.Key, bool) {
	for _, t := range r.chain {
		for _, tg := range t.targets {
			if tg.entry.ID != p.entryID || r.aff.lifetime(tg.provider) == 0 {
				continue
			}
			for _, k := range tg.provider.Keys {
				if k.ID == p.keyID && k.Enabled && !r.tried[pairKey(tg, k)] {
					return k, true
				}
			}
		}
	}
	return providers.Key{}, false
}
