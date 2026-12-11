package ai

import (
	"maps"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/services/ai/internal/store"
	"github.com/flagon-io/harbinger/services/ai/models"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// A call is recorded as what it used, never what it cost: an event a kind of token it used, none for a kind it
// didn't, each its tokens, its model and the call's ID; a prompt past its model's long-context threshold says so.
func TestUsageEvents(t *testing.T) {
	t.Parallel()
	s := &Service{}
	var long models.Model // a model that charges more for a long prompt, as the registry has it
	for _, m := range s.registry().All() {
		if m.LongContext != nil {
			long = m
			break
		}
	}
	if long.ID == "" {
		t.Skip("no model in the registry charges more for a long prompt")
	}
	workspace, id, at := uuid.New(), uuid.New(), time.Now()
	call := store.UsageToBillRow{ID: id, Provider: long.Provider, Model: long.ID, InputTokens: 1200,
		OutputTokens: 300, CacheWriteTokens: 50, CreatedAt: at}
	events := s.usageEvents(workspace, call)
	want := map[string]string{billingclient.MeterAIInputTokens: "1200", billingclient.MeterAIOutputTokens: "300",
		billingclient.MeterAICacheWriteTokens: "50"}
	if len(events) != len(want) {
		t.Fatalf("events: %+v, want one for each of %v", events, want)
	}
	for _, e := range events {
		if want[e.Meter] != e.Quantity || e.Key != id.String() || !e.At.Equal(at) ||
			e.Workspace.UUID() != workspace ||
			!maps.Equal(e.Dimensions, map[string]string{"model": long.Ref().String()}) {
			t.Errorf("event %+v, want %s of %s, keyed by the call, on its model", e, want[e.Meter], e.Meter)
		}
	}

	call.InputTokens = long.LongContext.AboveInputTokens + 1
	for _, e := range s.usageEvents(workspace, call) {
		if e.Dimensions["context"] != "long" {
			t.Errorf("a long prompt's %s: %v, want it marked long", e.Meter, e.Dimensions)
		}
	}
	call.Model = "a-model-gone-from-the-registry"
	for _, e := range s.usageEvents(workspace, call) {
		gone := long.Provider + ":a-model-gone-from-the-registry"
		if _, ok := e.Dimensions["context"]; ok || e.Dimensions["model"] != gone {
			t.Errorf("a model the registry doesn't know: %v, want its model alone", e.Dimensions)
		}
	}
}

// A call billing couldn't take waits longer the older it is, from 30 seconds to an hour.
func TestRetryAfter(t *testing.T) {
	t.Parallel()
	for age, want := range map[time.Duration]time.Duration{0: 30 * time.Second, 4 * time.Minute: time.Minute,
		24 * time.Hour: time.Hour} {
		if got := retryAfter(age); got != want {
			t.Errorf("retryAfter(%s) = %s, want %s", age, got, want)
		}
	}
}
