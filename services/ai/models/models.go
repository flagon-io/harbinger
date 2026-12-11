// Package models is the model registry: every model Harbinger may call, kept as data, a file a provider
// (docs/engineering/assistant.md#keeping-models-current). Each model's ID, its provider, the roles it suits and those
// it's its provider's default for, what it supports, its context limits, its price per kind of token, and where it is
// in its life: available, deprecated (with its retirement date) or retired.
//
// Nothing else lists models. The price table metering reads, the roles' defaults, the plans' defaults (a role, in the
// entitlements catalog, which this resolves), the boot checks and the choices the AI settings page offers all read
// from here. A new model is a one-file change: its provider's JSON.
package models

import (
	"cmp"
	"embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"slices"
	"strings"
	"time"
)

//go:embed *.json
var files embed.FS

// Role is what a model is asked for, never which model: the service asks for a role, and settings map each to a
// provider and model.
type Role string

// The roles.
const (
	// Fast is for quick, cheap work: classification, titles, and setup and help conversations by default.
	Fast Role = "fast"
	// Standard is for everyday work: what metered AI work on Pay as you go starts on.
	Standard Role = "standard"
	// Deep is for the hardest reasoning.
	Deep Role = "deep"
)

// Roles are every role, in order of capability.
var Roles = []Role{Fast, Standard, Deep}

// Valid says whether r is a role.
func (r Role) Valid() bool { return slices.Contains(Roles, r) }

// Thinking is how a model reasons before it answers, if it does.
type Thinking string

// The kinds of thinking.
const (
	// NoThinking is a model that answers straight away.
	NoThinking Thinking = "none"
	// Extended is thinking on a budget of tokens, set per request.
	Extended Thinking = "extended"
	// Adaptive is thinking the model decides for itself, its depth set by effort.
	Adaptive Thinking = "adaptive"
)

// Capabilities are what a model supports. A provider declares its own too (what its protocol can say); what a request
// uses is what both support, and the service degrades cleanly where one doesn't.
type Capabilities struct {
	// Streaming is the reply arriving as it's written; without it, the whole reply arrives at once.
	Streaming bool `json:"streaming"`
	// StrictTools is tool inputs guaranteed to match their schemas; every input is checked before it runs anyway.
	StrictTools bool `json:"strict_tools"`
	// Thinking is how it reasons.
	Thinking Thinking `json:"thinking"`
	// Effort is a request saying how hard to think.
	Effort bool `json:"effort"`
	// PromptCaching is a request's stable prefix being cached, and read back cheaper.
	PromptCaching bool `json:"prompt_caching"`
	// ServerFallback is the provider running a declined request again on another model, in the same call.
	ServerFallback bool `json:"server_fallback"`
	// SystemMessages is the model taking a system message partway through a conversation, after a person's message:
	// how what's true of each message is given to it. Without it, that goes in the person's message, after their words.
	SystemMessages bool `json:"system_messages"`
}

// Intersect is what a model with c supports through a provider whose protocol supports p: each feature both have.
// The model says how it thinks; the provider only whether its protocol can carry thinking at all.
func (c Capabilities) Intersect(p Capabilities) Capabilities {
	out := Capabilities{Streaming: c.Streaming && p.Streaming, StrictTools: c.StrictTools && p.StrictTools,
		Effort: c.Effort && p.Effort, PromptCaching: c.PromptCaching && p.PromptCaching,
		ServerFallback: c.ServerFallback && p.ServerFallback, SystemMessages: c.SystemMessages && p.SystemMessages,
		Thinking: c.Thinking}
	if p.Thinking == NoThinking || p.Thinking == "" {
		out.Thinking = NoThinking
	}
	return out
}

// Price is what a million tokens of each kind cost, in US dollars, as decimals: what the provider publishes.
type Price struct {
	Input      string `json:"input"`
	Output     string `json:"output"`
	CacheRead  string `json:"cache_read"`
	CacheWrite string `json:"cache_write"`
}

// LongContext is the price past a prompt's size, where a provider charges more for long prompts.
type LongContext struct {
	AboveInputTokens int64 `json:"above_input_tokens"`
	Price            Price `json:"price"`
}

// Status is where a model is in its life.
type Status string

// The statuses.
const (
	// Available is offered, and called.
	Available Status = "available"
	// Deprecated is still called, with a retirement date: workspaces that chose it are told, and an installation
	// configured with it warns at boot.
	Deprecated Status = "deprecated"
	// Retired is gone from its provider: never called. An installation configured with it doesn't start, and a
	// workspace that chose it falls back to its plan's default.
	Retired Status = "retired"
)

// Model is one model, as its provider's file has it.
type Model struct {
	ID       string `json:"id"`
	Provider string `json:"-"`
	Name     string `json:"name"`
	// Roles are those it suits: what a setting may map to it.
	Roles []Role `json:"roles"`
	// DefaultFor are the roles it's its provider's default for, where no setting says otherwise.
	DefaultFor      []Role       `json:"default_for,omitzero"`
	Capabilities    Capabilities `json:"capabilities"`
	ContextTokens   int64        `json:"context_tokens"`
	MaxOutputTokens int64        `json:"max_output_tokens"`
	// Price is nil where nobody knows it (a model an installation serves itself): usage of it is recorded,
	// flagged unpriced, never billed at zero.
	Price       *Price       `json:"price,omitzero"`
	LongContext *LongContext `json:"long_context,omitzero"`
	Status      Status       `json:"status"`
	// RetiresOn is the date its provider retires it: set when it's deprecated or retired, as YYYY-MM-DD.
	RetiresOn string `json:"retires_on,omitzero"`
}

// Ref is the model's reference, as settings write it: provider:id.
func (m Model) Ref() Ref { return Ref{Provider: m.Provider, ID: m.ID} }

// Suits says whether m may be mapped to r.
func (m Model) Suits(r Role) bool { return slices.Contains(m.Roles, r) }

// Retirement is when its provider retires it, if it says.
func (m Model) Retirement() (time.Time, bool) {
	if m.RetiresOn == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, m.RetiresOn)
	return t, err == nil
}

// Tokens is what a call used, by kind.
type Tokens struct {
	Input, Output, CacheRead, CacheWrite int64
}

// Cost is what tokens cost on m, in millionths of a US dollar, and whether m has a price at all: false for a model
// without one, whose usage is flagged unpriced rather than costed at zero.
func (m Model) Cost(t Tokens) (int64, bool) {
	if m.Price == nil {
		return 0, false
	}
	p := *m.Price
	if lc := m.LongContext; lc != nil && t.Input+t.CacheRead+t.CacheWrite > lc.AboveInputTokens {
		p = lc.Price
	}
	total := new(big.Rat)
	for _, line := range []struct {
		n     int64
		price string
	}{{t.Input, p.Input}, {t.Output, p.Output}, {t.CacheRead, p.CacheRead}, {t.CacheWrite, p.CacheWrite}} {
		usd, _ := new(big.Rat).SetString(line.price) // checked when the registry loaded
		total.Add(total, new(big.Rat).Mul(usd, big.NewRat(line.n, 1)))
	}
	// Dollars per million tokens times tokens is millionths of a dollar: rounded up, so a sliver is never free.
	q, r := new(big.Int).QuoRem(total.Num(), total.Denom(), new(big.Int))
	if r.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64(), true
}

// Ref names a model as settings do: its provider and its ID, "anthropic:claude-…".
type Ref struct {
	Provider string
	ID       string
}

func (r Ref) String() string { return r.Provider + ":" + r.ID }

// IsZero says whether r names nothing.
func (r Ref) IsZero() bool { return r == Ref{} }

// ParseRef reads "provider:id". The ID may itself hold colons (a gateway's model names often do); the provider never.
func ParseRef(s string) (Ref, error) {
	provider, id, ok := strings.Cut(s, ":")
	if !ok || provider == "" || id == "" {
		return Ref{}, fmt.Errorf("%q is not provider:model", s)
	}
	return Ref{Provider: provider, ID: id}, nil
}

// file is one provider's file.
type file struct {
	Provider string `json:"provider"`
	// ListURL is where the provider lists its models, for the scheduled check (.github/workflows/models.yml); empty
	// where it's each installation's own server.
	ListURL string  `json:"list_url"`
	Models  []Model `json:"models"`
	// Ignored are models the provider lists that the registry deliberately doesn't offer, by ID: older ones, chiefly,
	// so the scheduled check reports only what's new.
	Ignored []string `json:"ignored,omitempty"`
}

// Registry is every model, from the registry's files and any an installation adds.
type Registry struct {
	models   []Model
	listURLs map[string]string
	ignored  map[string][]string
}

// Official is the registry as this repository keeps it. It panics if a file is malformed, which its tests never let
// happen.
func Official() *Registry {
	r, err := Load(nil)
	if err != nil {
		panic(err)
	}
	return r
}

// Files are the registry's files, by name, for the tests and the scheduled check.
func Files() fs.FS { return files }

// FileOf is the file a provider's models are kept in, from the repository's root: where a new one is added.
func FileOf(provider string) string { return "services/ai/models/" + provider + ".json" }

// Load reads the registry's files, then extra, an installation's own file of models in the same form (AI_MODELS_FILE),
// for models it serves itself. Every model is checked: a malformed one is an error naming it.
func Load(extra []byte) (*Registry, error) {
	r := &Registry{listURLs: map[string]string{}, ignored: map[string][]string{}}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		raw, err := fs.ReadFile(files, e.Name())
		if err != nil {
			return nil, err
		}
		if err := r.add(raw, e.Name()); err != nil {
			return nil, err
		}
	}
	if len(extra) > 0 {
		if err := r.add(extra, "AI_MODELS_FILE"); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) add(raw []byte, from string) error {
	var f file
	if err := json.Unmarshal(raw, &f, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("models: %s: %w", from, err)
	}
	if f.Provider == "" {
		return fmt.Errorf("models: %s names no provider", from)
	}
	if f.ListURL != "" {
		r.listURLs[f.Provider] = f.ListURL
	}
	for _, m := range f.Models {
		m.Provider = f.Provider
		if err := check(m); err != nil {
			return fmt.Errorf("models: %s: %s: %w", from, m.ID, err)
		}
		if _, ok := r.Lookup(m.Ref()); ok {
			return fmt.Errorf("models: %s: %s is listed twice", from, m.Ref())
		}
		r.models = append(r.models, m)
	}
	for _, id := range f.Ignored {
		if _, ok := r.Lookup(Ref{Provider: f.Provider, ID: id}); ok || id == "" {
			return fmt.Errorf("models: %s: %q can't be both offered and ignored, or empty", from, id)
		}
		r.ignored[f.Provider] = append(r.ignored[f.Provider], id)
	}
	return nil
}

// check is a model being well formed.
func check(m Model) error {
	var errs []error
	if m.ID == "" || strings.TrimSpace(m.ID) != m.ID || m.Name == "" {
		errs = append(errs, errors.New("needs an id and a name"))
	}
	if len(m.Roles) == 0 {
		errs = append(errs, errors.New("suits no role"))
	}
	for _, role := range m.Roles {
		if !role.Valid() {
			errs = append(errs, fmt.Errorf("role %q is not one of %v", role, Roles))
		}
	}
	for _, role := range m.DefaultFor {
		if !m.Suits(role) {
			errs = append(errs, fmt.Errorf("is the default for %q, a role it doesn't suit", role))
		}
	}
	if !slices.Contains([]Thinking{NoThinking, Extended, Adaptive}, m.Capabilities.Thinking) {
		errs = append(errs, fmt.Errorf("thinking %q is not none, extended or adaptive", m.Capabilities.Thinking))
	}
	if m.ContextTokens <= 0 || m.MaxOutputTokens <= 0 || m.MaxOutputTokens > m.ContextTokens {
		errs = append(errs, errors.New("needs its context and output limits, the output within the context"))
	}
	if m.Price != nil {
		errs = append(errs, checkPrice(*m.Price))
	}
	if lc := m.LongContext; lc != nil {
		if m.Price == nil || lc.AboveInputTokens <= 0 {
			errs = append(errs, errors.New("a long-context price needs a price and a threshold"))
		}
		errs = append(errs, checkPrice(lc.Price))
	}
	switch m.Status {
	case Available:
		if m.RetiresOn != "" {
			errs = append(errs, errors.New("is available, with a retirement date: it's deprecated"))
		}
	case Deprecated, Retired:
		if _, ok := m.Retirement(); !ok {
			errs = append(errs, fmt.Errorf("is %s without a retires_on date (YYYY-MM-DD)", m.Status))
		}
	default:
		errs = append(errs, fmt.Errorf("status %q is not available, deprecated or retired", m.Status))
	}
	if len(m.DefaultFor) > 0 && (m.Status != Available || m.Price == nil) {
		errs = append(errs, errors.New("a default must be available and priced"))
	}
	return errors.Join(errs...)
}

func checkPrice(p Price) error {
	for _, v := range []string{p.Input, p.Output, p.CacheRead, p.CacheWrite} {
		r, ok := new(big.Rat).SetString(v)
		if !ok || r.Sign() < 0 || strings.ContainsAny(v, "/eE") {
			return fmt.Errorf("price %q is not a decimal number of dollars", v)
		}
	}
	return nil
}

// All are every model, by provider, then in the order their files list them.
func (r *Registry) All() []Model {
	out := slices.Clone(r.models)
	slices.SortStableFunc(out, func(a, b Model) int { return cmp.Compare(a.Provider, b.Provider) })
	return out
}

// Of are a provider's models.
func (r *Registry) Of(provider string) []Model {
	var out []Model
	for _, m := range r.models {
		if m.Provider == provider {
			out = append(out, m)
		}
	}
	return out
}

// Providers are the providers with a file, or with models.
func (r *Registry) Providers() []string {
	var out []string
	for p := range r.listURLs {
		out = append(out, p)
	}
	for _, m := range r.models {
		if !slices.Contains(out, m.Provider) {
			out = append(out, m.Provider)
		}
	}
	slices.Sort(out)
	return out
}

// ListURL is where provider lists its models, if it has one place for everyone.
func (r *Registry) ListURL(provider string) string { return r.listURLs[provider] }

// Ignored are the models of provider the registry deliberately doesn't offer, by ID.
func (r *Registry) Ignored(provider string) []string { return r.ignored[provider] }

// Lookup is the model ref names.
func (r *Registry) Lookup(ref Ref) (Model, bool) {
	for _, m := range r.models {
		if m.Ref() == ref {
			return m, true
		}
	}
	return Model{}, false
}

// Default is provider's default for role, if it has one.
func (r *Registry) Default(provider string, role Role) (Model, bool) {
	for _, m := range r.models {
		if m.Provider == provider && slices.Contains(m.DefaultFor, role) {
			return m, true
		}
	}
	return Model{}, false
}
