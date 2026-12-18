package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
)

// convID is the stable hash of the request's conversation, or "" when none is derivable.
// It is derived even when affinity is off, so session-keyed hosts still cache.
func (r *request) convID() string {
	if r.convSet {
		return r.conv
	}
	r.convSet = true
	af := r.aff
	if af == nil && r.pl.affinity {
		af = r.e.newAffinity(r.ctx, r.model.Name, r.hdr, r.pl)
	}
	if af != nil {
		sum := sha256.Sum256([]byte(af.key))
		r.conv = hex.EncodeToString(sum[:])
	}
	return r.conv
}

// hint is the cache hint the target's dialect wants. Optional hints go only to pinned conversations the client did not hint itself.
func (r *request) hint(a attempt) (hintField, string, bool) {
	p := a.t.provider
	f, v, ok := dialectFor(p).Hint(r.convID())
	if !ok || f.always {
		return f, v, ok
	}
	if af := r.aff; af == nil || af.hinted || af.lifetime(p) == 0 {
		return hintField{}, "", false
	}
	return f, v, true
}

func (r *request) setHintHeader(h http.Header, a attempt) {
	if f, v, ok := r.hint(a); ok && f.header != "" && h.Get(f.header) == "" {
		h.Set(f.header, v)
	}
}

// body encodes the request for the target: a body hint and the usage request when they apply.
func (r *request) body(a attempt) ([]byte, string) {
	f, v, hinted := r.hint(a)
	hinted = hinted && f.body != ""
	inject := r.injectUsage(a)
	think := r.thinking(a)
	drop := r.dropParams(a)
	if !hinted && !inject && len(drop) == 0 && !think.active() {
		return r.pl.build(a.t.entry.Model, a.t.provider.Kind)
	}
	b := maps.Clone(r.pl.body)
	if hinted {
		b[f.body], _ = json.Marshal(v)
	}
	if inject {
		b["stream_options"] = withIncludeUsage(b["stream_options"])
	}
	think.apply(b)
	for _, k := range drop {
		delete(b, k)
	}
	return withModel(b, a.t.entry.Model), "application/json"
}

// dropParams is the entry's field list, only for bodies re-emitted as is (not translated, not multipart).
func (r *request) dropParams(a attempt) []string {
	if r.pl.body == nil || r.pl.chat != nil && claudeShaped(a.t.provider.Kind) {
		return nil
	}
	return a.t.entry.DropParams
}
