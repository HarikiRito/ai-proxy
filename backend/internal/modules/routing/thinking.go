package routing

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

// thinkingFields are the client fields that express a reasoning request.
var thinkingFields = []string{"reasoning_effort", "reasoning", "thinking"}

// thinkingPlan edits a request body: drop the client's reasoning fields, then merge patch.
type thinkingPlan struct {
	strip bool
	patch map[string]json.RawMessage
}

func (p thinkingPlan) active() bool { return p.strip || len(p.patch) > 0 }

func (p thinkingPlan) apply(b map[string]json.RawMessage) {
	if p.strip {
		for _, k := range thinkingFields {
			delete(b, k)
		}
	}
	for k, v := range p.patch {
		b[k] = v
	}
}

// thinking maps the requested level (the virtual model's pin, else the client's) onto what the target model supports.
// Models without a map keep the client fields untouched unless a level is pinned.
func (r *request) thinking(a attempt) thinkingPlan {
	if r.pl.body == nil || claudeShaped(a.t.provider.Kind) {
		return thinkingPlan{}
	}
	pinned := r.model.Thinking
	levels := a.t.provider.ThinkingFor(a.t.entry.Model, r.model.Kind)
	if len(levels) == 0 {
		if pinned != "" {
			r.e.log.Debug("thinking pinned but model has no map", "model", r.model.Name, "target", a.t.entry.Model)
		}
		return thinkingPlan{strip: pinned != ""}
	}
	level := pinned
	if level == "" {
		if !slices.ContainsFunc(thinkingFields, func(k string) bool { _, ok := r.pl.body[k]; return ok }) {
			return thinkingPlan{}
		}
		level = requestedLevel(r.pl.body)
	}
	plan := thinkingPlan{strip: true}
	if level != "" {
		var patch map[string]json.RawMessage
		if json.Unmarshal([]byte(supportedLevel(levels, level).Params), &patch) == nil {
			plan.patch = patch
		}
	}
	return plan
}

// supportedLevel rounds up to the nearest supported level, capping at the strongest.
func supportedLevel(levels []providers.ThinkingLevel, want string) providers.ThinkingLevel {
	rank := func(l string) int { return slices.Index(virtualmodels.ThinkingLevels, l) }
	for _, l := range levels {
		if rank(l.Level) >= rank(want) {
			return l
		}
	}
	return levels[len(levels)-1]
}

// requestedLevel reads the client's level: thinking disabled wins, then reasoning.effort, then reasoning_effort.
func requestedLevel(body map[string]json.RawMessage) string {
	var th struct{ Type string }
	if json.Unmarshal(body["thinking"], &th) == nil && strings.EqualFold(th.Type, "disabled") {
		return "none"
	}
	var rs struct{ Effort string }
	var eff string
	_ = json.Unmarshal(body["reasoning"], &rs)
	_ = json.Unmarshal(body["reasoning_effort"], &eff)
	for _, s := range []string{rs.Effort, eff} {
		if s = strings.ToLower(s); slices.Contains(virtualmodels.ThinkingLevels, s) {
			return s
		}
	}
	return ""
}
