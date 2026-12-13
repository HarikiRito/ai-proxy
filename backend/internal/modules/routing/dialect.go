package routing

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
)

// Dialect turns one provider's raw usage and cache-hint conventions into what the engine understands.
// A new provider is one dialect plus one registry line.
type Dialect interface {
	// Usage reads a buffered answer.
	Usage(body []byte) (Usage, bool)
	// StreamUsage reads one SSE data payload; only the fields it knows are set, the rest stay as they were.
	StreamUsage(event []byte) (Usage, bool)
	// Hint is the cache/session hint for a conversation id (empty when none is derivable).
	Hint(conv string) (hintField, string, bool)
}

// hintField is where a host reads its cache hint: a body field or a header.
// always = sent even when affinity is off, because the host cannot cache without it.
type hintField struct {
	body, header string
	always       bool
}

type dialectRule struct {
	kind providers.Kind
	host string // the host or any subdomain of it
	d    Dialect
}

var registry = []dialectRule{
	{providers.KindOpenAICompatible, "opencode.ai", opencodeGo},
	{providers.KindAnthropic, "opencode.ai", opencodeMessages},
	{providers.KindOpenAICompatible, "deepseek.com", deepseek},
	{providers.KindOpenAICompatible, "api.openai.com", chatDialect{cache: cachedDetail, hint: bodyHint("prompt_cache_key")}},
	{providers.KindOpenAICompatible, "openrouter.ai", chatDialect{cache: cachedDetail, hint: bodyHint("session_id")}},
	{providers.KindOpenAICompatible, "fireworks.ai", chatDialect{cache: cachedDetail, hint: headerHint("X-Session-Affinity")}},
}

// dialectFor resolves a target once per attempt: first matching registry rule, else the kind's generic dialect.
func dialectFor(p providers.Provider) Dialect {
	var host string
	if u, err := url.Parse(p.BaseURL); err == nil {
		host = strings.ToLower(u.Hostname())
	}
	for _, r := range registry {
		if r.kind == p.Kind && inDomain(host, r.host) {
			return r.d
		}
	}
	if claudeShaped(p.Kind) {
		return claudeDialect{}
	}
	return chatDialect{cache: cachedDetail}
}

func inDomain(host, domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }

func bodyHint(field string) func(string) (hintField, string, bool) {
	return func(conv string) (hintField, string, bool) { return hintField{body: field}, conv, conv != "" }
}

func headerHint(name string) func(string) (hintField, string, bool) {
	return func(conv string) (hintField, string, bool) { return hintField{header: name}, conv, conv != "" }
}

// rawChatUsage is the union of the usage spellings of OpenAI-style hosts.
type rawChatUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"` // DeepSeek
	Opencode             struct {
		Tokens struct {
			CacheRead    int `json:"cache_read"`
			CacheWrite5m int `json:"cache_write_5m"`
			CacheWrite1h int `json:"cache_write_1h"`
		}
	} `json:"opencode"`
}

func cachedDetail(u rawChatUsage) (int, *int) { return u.PromptTokensDetails.CachedTokens, nil }

// chatDialect reads OpenAI-style usage; cache picks the host's cache counts and hint its hint.
type chatDialect struct {
	cache func(rawChatUsage) (read int, write *int)
	hint  func(conv string) (hintField, string, bool)
}

func (d chatDialect) Usage(data []byte) (Usage, bool) {
	var in struct{ Usage *rawChatUsage }
	if !bytes.Contains(data, usageMarker) || json.Unmarshal(data, &in) != nil || in.Usage == nil {
		return Usage{}, false
	}
	read, write := d.cache(*in.Usage)
	return Usage{In: &in.Usage.PromptTokens, Out: &in.Usage.CompletionTokens, CacheRead: &read, CacheCreation: write}, true
}

func (d chatDialect) StreamUsage(event []byte) (Usage, bool) { return d.Usage(event) }

func (d chatDialect) Hint(conv string) (hintField, string, bool) {
	if d.hint == nil {
		return hintField{}, "", false
	}
	return d.hint(conv)
}

var deepseek = chatDialect{cache: func(u rawChatUsage) (int, *int) {
	return max(u.PromptCacheHitTokens, u.PromptTokensDetails.CachedTokens), nil
}}

// opencodeGo ties requests to a session by header, which OpenCode needs to cache at all; random when no conversation is known.
var opencodeGo = chatDialect{cache: func(u rawChatUsage) (int, *int) {
	t := u.Opencode.Tokens
	write := t.CacheWrite5m + t.CacheWrite1h
	return cmpOr(u.PromptTokensDetails.CachedTokens, t.CacheRead), &write
}, hint: opencodeSession}

var opencodeMessages = claudeDialect{hint: opencodeSession}

func opencodeSession(conv string) (hintField, string, bool) {
	if conv == "" {
		conv = uuid.NewString()
	}
	return hintField{header: "X-Opencode-Session", always: true}, conv, true
}

// claudeDialect reads Anthropic messages usage; a stream gives input and cache in message_start, output in message_delta.
type claudeDialect struct {
	hint func(conv string) (hintField, string, bool)
}

func (claudeDialect) Usage(data []byte) (Usage, bool) {
	var in struct{ Usage *claudeUsage }
	if json.Unmarshal(data, &in) != nil || in.Usage == nil {
		return Usage{}, false
	}
	return in.Usage.tokens(), true
}

func (claudeDialect) StreamUsage(data []byte) (Usage, bool) {
	var ev struct {
		Type    string
		Message struct{ Usage claudeUsage }
		Usage   claudeUsage
	}
	if !bytes.Contains(data, usageMarker) || json.Unmarshal(data, &ev) != nil {
		return Usage{}, false
	}
	switch ev.Type {
	case "message_start":
		return ev.Message.Usage.tokens(), true
	case "message_delta":
		u := Usage{Out: &ev.Usage.OutputTokens}
		if ev.Usage.CacheReadInputTokens > 0 {
			u.CacheRead = &ev.Usage.CacheReadInputTokens
		}
		return u, true
	}
	return Usage{}, false
}

func (d claudeDialect) Hint(conv string) (hintField, string, bool) {
	if d.hint == nil {
		return hintField{}, "", false
	}
	return d.hint(conv)
}
