package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/flagon-io/harbinger/internal/entitlements"
	aiclient "github.com/flagon-io/harbinger/services/ai/client"
	billingclient "github.com/flagon-io/harbinger/services/billing/client"
)

// Rating (docs/engineering/billing.md#the-usage-ledger): the ledger keeps measurements, never money. A meter the catalog
// prices per unit of what it counts (requests, emails) is recorded as that. AI is priced per US dollar of model cost,
// and that's no measurement: it's recorded as tokens, a meter a kind of token, each event's model a dimension, and
// rated into the catalog's `ai` meter here, when a month is worked out, at each model's published prices then, from
// the model registry, which the ai service keeps and serves through its client. Exact throughout: a month's tokens
// are summed by meter and model, priced, and added up as exact decimals, and only the invoice rounds, once a line.
//
// Tokens on a model the registry has no price for any more (an installation's own model whose price was taken out of
// its file) aren't rated: never as if they cost nothing, nor guessed. They're left out of the month's `ai`, which says
// so (MeterMonth.Unrated), and logged as an error, so an operator gives the model its price; the tokens stay in the
// ledger, and the month rates them as soon as it has one.

// ModelPrices are the models' prices AI's tokens are rated at: ai's client.
type ModelPrices interface {
	ModelPrices(ctx context.Context) ([]aiclient.ModelPrice, error)
}

// tokenKind is which of a model's prices a meter's tokens are rated at.
type tokenKind int

const (
	inputTokens tokenKind = iota
	outputTokens
	cacheReadTokens
	cacheWriteTokens
)

// ratedMeter is a meter recorded as a measurement and rated into a catalog meter.
type ratedMeter struct {
	// into is the catalog meter it's billed under.
	into string
	kind tokenKind
}

// rated are the meters billing rates into the catalog's, by their ID.
var rated = map[string]ratedMeter{
	billingclient.MeterAIInputTokens:      {into: "ai", kind: inputTokens},
	billingclient.MeterAIOutputTokens:     {into: "ai", kind: outputTokens},
	billingclient.MeterAICacheReadTokens:  {into: "ai", kind: cacheReadTokens},
	billingclient.MeterAICacheWriteTokens: {into: "ai", kind: cacheWriteTokens},
}

// ratedOnly says whether a catalog meter's usage comes only from rating: never recorded itself.
func ratedOnly(meter string) bool {
	for _, r := range rated {
		if r.into == meter {
			return true
		}
	}
	return false
}

// maxDimensions is how many dimensions an event may have.
const maxDimensions = 8

// dimensionKey is a dimension's key: lowercase letters, digits and underscores, starting with a letter.
var dimensionKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// recordable says whether an event of meter with dimensions may be recorded: a catalog meter that isn't only rated,
// or a rated one, with dimensions that are few and small, and, for a rated meter, its model and nothing it doesn't
// take.
func recordable(meter string, dimensions map[string]string) bool {
	if len(dimensions) > maxDimensions {
		return false
	}
	for k, v := range dimensions {
		if !dimensionKey.MatchString(k) || v == "" || utf8.RuneCountInString(v) > 200 || !utf8.ValidString(v) {
			return false
		}
	}
	if _, ok := rated[meter]; ok {
		for k, v := range dimensions {
			switch {
			case k == billingclient.DimensionModel:
			case k == billingclient.DimensionContext && v == billingclient.ContextLong:
			default:
				return false
			}
		}
		return dimensions[billingclient.DimensionModel] != ""
	}
	_, ok := entitlements.MeterByID(meter)
	return ok && !ratedOnly(meter)
}

// measured is some of a period's usage of one meter with one set of dimensions, summed: what the ledger holds.
type measured struct {
	meter      string
	dimensions map[string]string
	quantity   *big.Rat
}

// errNoPrices is a period with tokens to rate and nowhere to find prices.
var errNoPrices = errors.New("billing: AI tokens to rate, and no model prices (WithModelPrices)")

// rate is a period's usage by catalog meter, its rated meters priced at prices (nil, it asks s.prices, once there's
// anything to rate), and the catalog meters some of whose usage couldn't be rated. A row of a meter that's only
// rated, recorded as itself, is left out: nothing records one.
func (s *Service) rate(ctx context.Context, workspace uuid.UUID, rows []measured) (entitlements.Usage,
	map[string]bool, error) {
	usage, sums := entitlements.Usage{}, map[string]*big.Rat{}
	add := func(meter string, q *big.Rat) {
		if sums[meter] == nil {
			sums[meter] = new(big.Rat)
		}
		sums[meter].Add(sums[meter], q)
	}
	unrated := map[string]bool{}
	var byModel map[string]aiclient.ModelPrice
	for _, r := range rows {
		m, isRated := rated[r.meter]
		if !isRated {
			if !ratedOnly(r.meter) {
				add(r.meter, r.quantity)
			}
			continue
		}
		add(m.into, new(big.Rat)) // rated, if only to zero: counted
		if byModel == nil {
			if s.prices == nil {
				return nil, nil, errNoPrices
			}
			prices, err := s.prices.ModelPrices(ctx)
			if err != nil {
				return nil, nil, fmt.Errorf("billing: the models' prices: %w", err)
			}
			byModel = make(map[string]aiclient.ModelPrice, len(prices))
			for _, p := range prices {
				byModel[p.Model] = p
			}
		}
		model := r.dimensions[billingclient.DimensionModel]
		perMillion, ok := priceOf(byModel[model], m.kind, r.dimensions[billingclient.DimensionContext])
		if !ok {
			unrated[m.into] = true
			slog.ErrorContext(ctx, "AI tokens on a model with no price in the model registry: left out of the month "+
				"until it has one", "workspace_id", workspace.String(), "meter", r.meter, "model", model)
			continue
		}
		add(m.into, new(big.Rat).Mul(r.quantity, new(big.Rat).Quo(perMillion, big.NewRat(1_000_000, 1))))
	}
	for meter, q := range sums {
		usage[meter] = decimal(q)
	}
	return usage, unrated, nil
}

// priceOf is what a million tokens of kind cost on the model p prices, past the long-context threshold where
// promptSize (the event's context dimension) says the prompt was, at its base price where the model no longer charges
// more for one, and whether it has a price.
func priceOf(p aiclient.ModelPrice, kind tokenKind, promptSize string) (*big.Rat, bool) {
	if p.Model == "" {
		return nil, false
	}
	price := p.Price
	if promptSize == billingclient.ContextLong && p.LongContext != nil {
		price = p.LongContext.Price
	}
	raw := [...]string{inputTokens: price.Input, outputTokens: price.Output, cacheReadTokens: price.CacheRead,
		cacheWriteTokens: price.CacheWrite}[kind]
	r, ok := new(big.Rat).SetString(raw)
	if !ok || r.Sign() < 0 {
		return nil, false
	}
	return r, true
}

// decimal is r, never negative, as an exact decimal: its denominator divides a power of ten, as every amount here is
// tokens times dollars written as decimals, per a million. One that doesn't is written as a fraction, still exact.
func decimal(r *big.Rat) string {
	scaled, ten := new(big.Rat).Set(r), big.NewRat(10, 1)
	for places := range 61 {
		if scaled.IsInt() {
			if places == 0 {
				return r.Num().String()
			}
			s := strings.TrimRight(r.FloatString(places), "0")
			return strings.TrimSuffix(s, ".")
		}
		scaled.Mul(scaled, ten)
	}
	return r.RatString()
}
