// Package providers owns upstream AI providers and their encrypted API keys.
package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/HarikiRito/ai-proxy/backend/internal/ent"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

type Kind string

const (
	KindOpenAICompatible Kind = "openai_compatible"
	KindAnthropic        Kind = "anthropic"
)

const (
	maskPrefix         = "••••"
	shortMaskKeyLen    = 12
	longMaskKeyLen     = 24
	maskHead, maskTail = 6, 4
)

// Cipher seals and opens secrets; defined here so the module does not depend on a concrete implementation.
type Cipher interface {
	Encrypt(plaintext []byte) ([]byte, error)
	Decrypt(sealed []byte) ([]byte, error)
}

type Deps struct {
	DB     *ent.Client
	Cipher Cipher
}

// Model is a model id a provider serves, used for one model kind.
type Model struct {
	ID       string
	Kind     virtualmodels.Kind
	Thinking []ThinkingLevel // ordered weakest first; empty = request fields pass through
}

// ThinkingLevel is a canonical level the model supports; Params is the JSON object merged into the request body to select it.
type ThinkingLevel struct {
	Level  string
	Params string
}

// Path replaces the default upstream path of a model kind, appended to the base URL verbatim.
type Path struct {
	Kind virtualmodels.Kind
	Path string
}

var modelKinds = []virtualmodels.Kind{virtualmodels.KindChat, virtualmodels.KindDecision, virtualmodels.KindTranscription}

// Provider never carries a secret; Capacity is the sum of max in flight over enabled keys, limited by MaxInFlight.
type Provider struct {
	ID                   string
	Name                 string
	Kind                 Kind
	BaseURL              string
	Enabled              bool
	Models               []Model
	Paths                []Path // only kinds with an override
	CacheAffinitySeconds int
	MaxInFlight          int // provider-wide cap over all its keys; 0 = unlimited
	Capacity             int
	Keys                 []Key
}

type Key struct {
	ID          string
	Name        string
	Enabled     bool
	MaxInFlight int
	Weight      int
	MaskedKey   string
}

// ProviderInput is used for create (Name, Kind, BaseURL required) and update (nil fields stay unchanged).
type ProviderInput struct {
	Name                 *string
	Kind                 *Kind
	BaseURL              *string
	Enabled              *bool
	Models               []Model // nil = unchanged
	Paths                []Path  // nil = unchanged; empty paths are dropped
	CacheAffinitySeconds *int
	MaxInFlight          *int // 0 removes the cap
}

// KeyInput is used for add (Name, Secret, MaxInFlight required) and update (nil fields stay unchanged).
type KeyInput struct {
	Name        *string
	Secret      *string
	Enabled     *bool
	MaxInFlight *int
	Weight      *int
}

// UserError is safe to show to the owner (validation, not found, conflicts).
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

func userError(msg string) error { return &UserError{Msg: msg} }

type Service struct {
	store  *store
	cipher Cipher
}

func New(d Deps) *Service {
	s := &Service{cipher: d.Cipher}
	s.store = &store{db: d.DB, mask: s.mask}
	return s
}

func (s *Service) ListProviders(ctx context.Context) ([]Provider, error) {
	return s.store.list(ctx)
}

func (s *Service) CreateProvider(ctx context.Context, in ProviderInput) (Provider, error) {
	in = trimProvider(in)
	if err := validateProviderCreate(in); err != nil {
		return Provider{}, err
	}
	return s.store.create(ctx, in)
}

func (s *Service) UpdateProvider(ctx context.Context, id string, in ProviderInput) (Provider, error) {
	in = trimProvider(in)
	if err := validateProvider(in); err != nil {
		return Provider{}, err
	}
	return s.store.update(ctx, id, in)
}

// PathFor is the upstream path override for a model kind, or "" for the default.
func (p Provider) PathFor(kind virtualmodels.Kind) string {
	for _, o := range p.Paths {
		if o.Kind == kind {
			return o.Path
		}
	}
	return ""
}

// ThinkingFor is the thinking map of a model, empty when the model is unknown or has none.
func (p Provider) ThinkingFor(model string, kind virtualmodels.Kind) []ThinkingLevel {
	for _, m := range p.Models {
		if m.ID == model && m.Kind == kind {
			return m.Thinking
		}
	}
	return nil
}

func (s *Service) DeleteProvider(ctx context.Context, id string) error {
	return s.store.delete(ctx, id)
}

func (s *Service) AddKey(ctx context.Context, providerID string, in KeyInput) (Key, error) {
	in = trimKey(in)
	if err := validateKeyCreate(in); err != nil {
		return Key{}, err
	}
	sealed, err := s.seal(*in.Secret)
	if err != nil {
		return Key{}, err
	}
	return s.store.addKey(ctx, providerID, in, sealed)
}

func (s *Service) UpdateKey(ctx context.Context, id string, in KeyInput) (Key, error) {
	in = trimKey(in)
	if err := validateKey(in); err != nil {
		return Key{}, err
	}
	var sealed []byte
	if in.Secret != nil {
		var err error
		if sealed, err = s.seal(*in.Secret); err != nil {
			return Key{}, err
		}
	}
	return s.store.updateKey(ctx, id, in, sealed)
}

func (s *Service) seal(secret string) ([]byte, error) {
	ciphertext, err := s.cipher.Encrypt([]byte(secret))
	if err != nil {
		return nil, err
	}
	return ciphertext, nil
}

func (s *Service) DeleteKey(ctx context.Context, id string) error {
	return s.store.deleteKey(ctx, id)
}

// Reveal decrypts a key for upstream use; never expose the result through the API.
func (s *Service) Reveal(ctx context.Context, keyID string) (string, error) {
	sealed, err := s.store.ciphertext(ctx, keyID)
	if err != nil {
		return "", err
	}
	plain, err := s.cipher.Decrypt(sealed)
	return string(plain), err
}

func validateProviderCreate(in ProviderInput) error {
	switch {
	case in.Name == nil:
		return userError("name is required")
	case in.Kind == nil:
		return userError("kind is required")
	case in.BaseURL == nil:
		return userError("base URL is required")
	}
	return validateProvider(in)
}

func validateProvider(in ProviderInput) error {
	if in.Name != nil && *in.Name == "" {
		return userError("name is required")
	}
	if in.Kind != nil && !slices.Contains([]Kind{KindOpenAICompatible, KindAnthropic}, *in.Kind) {
		return userError("unknown kind")
	}
	if in.BaseURL != nil && !validBaseURL(*in.BaseURL) {
		return userError("base URL must be an http(s) URL with a host and no credentials, query or fragment")
	}
	if err := validateModelsPaths(in); err != nil {
		return err
	}
	if in.CacheAffinitySeconds != nil && *in.CacheAffinitySeconds < 0 {
		return userError("cache affinity seconds must be 0 or more")
	}
	if in.MaxInFlight != nil && *in.MaxInFlight < 0 {
		return userError("max in flight must be 0 (unlimited) or more")
	}
	return nil
}

func validateModelsPaths(in ProviderInput) error {
	for _, m := range in.Models {
		if !slices.Contains(modelKinds, m.Kind) {
			return userError("unknown model kind")
		}
		if err := validateThinking(m.Thinking); err != nil {
			return err
		}
	}
	for _, o := range in.Paths {
		switch {
		case !slices.Contains(modelKinds, o.Kind):
			return userError("unknown path kind")
		case !strings.HasPrefix(o.Path, "/") || strings.ContainsAny(o.Path, "? \t\r\n#") || strings.Contains(o.Path, "://"):
			return userError("path must start with / and contain no scheme, whitespace, ? or #")
		}
	}
	return nil
}

const maxThinkingParamsLen = 4096

func validateThinking(levels []ThinkingLevel) error {
	seen := map[string]bool{}
	for _, l := range levels {
		var obj map[string]json.RawMessage
		switch {
		case !slices.Contains(virtualmodels.ThinkingLevels, l.Level):
			return userError("unknown thinking level " + strconv.Quote(l.Level))
		case seen[l.Level]:
			return userError("duplicate thinking level " + strconv.Quote(l.Level))
		case len(l.Params) > maxThinkingParamsLen:
			return userError(fmt.Sprintf("thinking params for %q are longer than %d characters", l.Level, maxThinkingParamsLen))
		case json.Unmarshal([]byte(l.Params), &obj) != nil || obj == nil:
			return userError(fmt.Sprintf("thinking params for %q must be a JSON object", l.Level))
		}
		seen[l.Level] = true
	}
	return nil
}

func validBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func trim(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	return &t
}

func trimProvider(in ProviderInput) ProviderInput {
	in.Name, in.BaseURL = trim(in.Name), trim(in.BaseURL)
	if in.Models != nil {
		in.Models = cleanModels(in.Models)
	}
	if in.Paths != nil {
		in.Paths = cleanPaths(in.Paths)
	}
	return in
}

func trimKey(in KeyInput) KeyInput {
	in.Name, in.Secret = trim(in.Name), trim(in.Secret)
	return in
}

func validateKeyCreate(in KeyInput) error {
	switch {
	case in.Name == nil:
		return userError("name is required")
	case in.Secret == nil:
		return userError("secret is required")
	case in.MaxInFlight == nil:
		return userError("max in flight is required")
	}
	return validateKey(in)
}

func validateKey(in KeyInput) error {
	if in.Name != nil && *in.Name == "" {
		return userError("name is required")
	}
	if in.Secret != nil && *in.Secret == "" {
		return userError("secret is required")
	}
	if in.MaxInFlight != nil && *in.MaxInFlight < 1 {
		return userError("max in flight must be at least 1")
	}
	if in.Weight != nil && *in.Weight < 1 {
		return userError("weight must be at least 1")
	}
	return nil
}

// cleanModels trims ids and drops blanks and duplicates by (id, kind); thinking levels are put in canonical order.
func cleanModels(models []Model) []Model {
	out := make([]Model, 0, len(models))
	for _, m := range models {
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" || slices.ContainsFunc(out, func(o Model) bool { return o.ID == m.ID && o.Kind == m.Kind }) {
			continue
		}
		m.Thinking = sortedThinking(m.Thinking)
		out = append(out, m)
	}
	return out
}

func sortedThinking(levels []ThinkingLevel) []ThinkingLevel {
	out := slices.Clone(levels)
	for i := range out {
		out[i].Level, out[i].Params = strings.TrimSpace(out[i].Level), strings.TrimSpace(out[i].Params)
	}
	slices.SortStableFunc(out, func(a, b ThinkingLevel) int {
		return slices.Index(virtualmodels.ThinkingLevels, a.Level) - slices.Index(virtualmodels.ThinkingLevels, b.Level)
	})
	return out
}

// cleanPaths trims paths and drops empty ones (back to the default).
func cleanPaths(paths []Path) []Path {
	out := make([]Path, 0, len(paths))
	for _, o := range paths {
		if o.Path = strings.TrimSpace(o.Path); o.Path != "" {
			out = append(out, o)
		}
	}
	return out
}

// mask is computed on read from the ciphertext; the longer the secret, the more of it is safe to show.
func (s *Service) mask(ciphertext []byte) string {
	plain, err := s.cipher.Decrypt(ciphertext)
	if err != nil {
		return maskPrefix
	}
	secret := string(plain)
	switch {
	case len(secret) >= longMaskKeyLen:
		return secret[:maskHead] + "…" + secret[len(secret)-maskTail:]
	case len(secret) >= shortMaskKeyLen:
		return maskPrefix + secret[len(secret)-maskTail:]
	}
	return maskPrefix
}

// ByIDs is the batch lookup for other modules; unknown or malformed ids are ignored.
func (s *Service) ByIDs(ctx context.Context, ids []string) (map[string]Provider, error) {
	return s.store.byIDs(ctx, ids)
}
