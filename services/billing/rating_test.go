package billing_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	"github.com/flagon-io/harbinger/services/billing"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// prices are the models' prices, as ai's client answers with them: the registry's, as the test sets them.
type prices []aiclient.ModelPrice

func (p prices) ModelPrices(context.Context) ([]aiclient.ModelPrice, error) { return p, nil }

// published are two models' prices per million tokens, as the registry has them: one charging more for a long prompt.
var published = prices{
	{Model: "anthropic:example-standard", Price: aiclient.TokenPrice{Input: "2", Output: "10", CacheRead: "0.10",
		CacheWrite: "2.50"}},
	{Model: "anthropic:example-fast", Price: aiclient.TokenPrice{Input: "0.10", Output: "0.50", CacheRead: "0.01",
		CacheWrite: "0.125"}, LongContext: &aiclient.LongContextPrice{AboveInputTokens: 100000,
		Price: aiclient.TokenPrice{Input: "0.50", Output: "2.50", CacheRead: "0.05", CacheWrite: "0.625"}}},
}

// AI is recorded as tokens, each event's model a dimension, and rated into the `ai` meter's dollars when a month is
// worked out, at the models' prices then: exactly what the calls cost at those prices, each token kind at its own
// price, a long prompt at its model's long-context price, a retry counted once, and each workspace its own. Tokens on
// a model with no price aren't rated as free: they're left out, and the meter says so.
func TestAITokensAreRatedAtTheModelsPrices(t *testing.T) {
	t.Parallel()
	pool := open(t)
	svc := billing.New(pool).WithModelPrices(published)
	acme, globex := uuid.NewV7(), uuid.NewV7()
	now := time.Now()
	start, end := billing.MonthOf(now)
	sonnet := map[string]string{billingclient.DimensionModel: "anthropic:example-standard"}
	haikuLong := map[string]string{billingclient.DimensionModel: "anthropic:example-fast",
		billingclient.DimensionContext: billingclient.ContextLong}
	record := func(ws uuid.UUID, meter, tokens string, dims map[string]string, key string) {
		t.Helper()
		if _, err := svc.Record(t.Context(), ws, meter, tokens, dims, key, now); err != nil {
			t.Fatalf("recording %s %s: %v", tokens, meter, err)
		}
	}
	// A call on the standard model, sent twice: 1,000 input tokens at $2 a million, 500 output at $10, 10,000 read from the cache
	// at $0.10 and 2,000 written to it at $2.50: $0.002 + $0.005 + $0.001 + $0.005, $0.013.
	for range 2 {
		record(acme, billingclient.MeterAIInputTokens, "1000", sonnet, "call-1")
		record(acme, billingclient.MeterAIOutputTokens, "500", sonnet, "call-1")
		record(acme, billingclient.MeterAICacheReadTokens, "10000", sonnet, "call-1")
		record(acme, billingclient.MeterAICacheWriteTokens, "2000", sonnet, "call-1")
	}
	// A long prompt on the fast model: 200,000 input tokens at its long-context $0.50, 1,000 output at $2.50: $0.1025.
	record(acme, billingclient.MeterAIInputTokens, "200000", haikuLong, "call-2")
	record(acme, billingclient.MeterAIOutputTokens, "1000", haikuLong, "call-2")
	// Globex's own call, by the same identifier: 100,000 output tokens on the standard model, $1; and a model with no price.
	record(globex, billingclient.MeterAIOutputTokens, "100000", sonnet, "call-1")
	record(globex, billingclient.MeterAIInputTokens, "5000",
		map[string]string{billingclient.DimensionModel: "local:served-here"}, "call-2")

	for _, c := range []struct {
		name      string
		workspace uuid.UUID
		want      string
		unrated   bool
	}{{"Acme", acme, "0.1155", false}, {"Globex", globex, "1", true}} {
		usage, unrated, err := svc.Usage(t.Context(), c.workspace, start, end)
		if err != nil {
			t.Fatal(err)
		}
		if usage["ai"] != c.want || unrated["ai"] != c.unrated {
			t.Errorf("%s's AI: $%s, unrated %v; want $%s, unrated %v", c.name, usage["ai"], unrated["ai"], c.want,
				c.unrated)
		}
		for meter := range usage {
			if meter != "ai" {
				t.Errorf("%s's usage has %s: tokens are rated into ai, never billed as themselves", c.name, meter)
			}
		}
	}

	// Without the models' prices, tokens are never rated at all.
	if _, _, err := billing.New(pool).Usage(t.Context(), acme, start, end); err == nil {
		t.Error("rating tokens without the models' prices: no error")
	}
	failing := billing.New(pool).WithModelPrices(unreachable{})
	if _, _, err := failing.Usage(t.Context(), acme, start, end); err == nil {
		t.Error("rating tokens with ai out of reach: no error")
	}
}

type unreachable struct{}

func (unreachable) ModelPrices(context.Context) ([]aiclient.ModelPrice, error) {
	return nil, errors.New("out of reach")
}

// The ledger takes measurements alone: `ai` itself, the dollars it's rated into, is refused, as is a token without
// its model, or with a dimension the meter doesn't take; any meter's dimensions are few and small.
func TestUsageDimensionsAreChecked(t *testing.T) {
	t.Parallel()
	svc := billing.New(open(t))
	ws, now := uuid.NewV7(), time.Now()
	model := billingclient.DimensionModel
	long := string(make([]byte, 201))
	for _, c := range []struct {
		meter string
		dims  map[string]string
	}{
		{"ai", nil},
		{billingclient.MeterAIInputTokens, nil},
		{billingclient.MeterAIInputTokens, map[string]string{model: ""}},
		{billingclient.MeterAIInputTokens, map[string]string{model: "anthropic:m", "region": "us"}},
		{billingclient.MeterAIInputTokens, map[string]string{model: "anthropic:m", "context": "short"}},
		{"requests", map[string]string{"Bad-Key": "x"}},
		{"requests", map[string]string{"key": long}},
		{"requests", map[string]string{"a": "1", "b": "1", "c": "1", "d": "1", "e": "1", "f": "1", "g": "1",
			"h": "1", "i": "1"}},
	} {
		if _, err := svc.Record(t.Context(), ws, c.meter, "1", c.dims, "k", now); !errors.Is(err, billing.ErrUsage) {
			t.Errorf("recording %s with %v: %v, want ErrUsage", c.meter, c.dims, err)
		}
	}
	if _, err := svc.Record(t.Context(), ws, "requests", "1", map[string]string{"endpoint": "list"}, "k", now); err != nil {
		t.Errorf("a catalog meter with a dimension: %v", err)
	}
}
