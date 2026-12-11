// Package client is the ai service's client, for other services: its internal endpoints, over HTTP (internal/rpc), in
// process or remote. It holds the endpoints' wire format, which the service answers in.
package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/flagon-io/harbinger/internal/rpc"
)

// ModelPricesPath is the model registry's prices: ModelPricesRequest in; 200 with ModelPrices, every model the
// installation knows that has a price, its own models' included. What billing rates AI's tokens with, as they are
// when it asks: the registry is the one place a model's price is kept.
const ModelPricesPath = "/model-prices"

// ModelPricesRequest asks for the prices. Empty: it's every model's.
type ModelPricesRequest struct{}

// ModelPrices are the models' prices.
type ModelPrices struct {
	Models []ModelPrice `json:"models"`
}

// ModelPrice is one model's price.
type ModelPrice struct {
	// Model is the model, as the registry names it: provider:id.
	Model string `json:"model"`
	// Price is what a million tokens of each kind cost.
	Price TokenPrice `json:"price"`
	// LongContext is the price of a prompt past AboveInputTokens, where the provider charges more for long prompts;
	// nil where it doesn't.
	LongContext *LongContextPrice `json:"long_context,omitempty"`
}

// TokenPrice is what a million tokens of each kind cost, in US dollars, as exact decimals: what the provider
// publishes.
type TokenPrice struct {
	Input      string `json:"input"`
	Output     string `json:"output"`
	CacheRead  string `json:"cache_read"`
	CacheWrite string `json:"cache_write"`
}

// LongContextPrice is the price past a prompt's size.
type LongContextPrice struct {
	AboveInputTokens int64      `json:"above_input_tokens"`
	Price            TokenPrice `json:"price"`
}

// Client calls the ai service.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// AI_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// ModelPrices are the prices of every model the installation knows that has one.
func (c *Client) ModelPrices(ctx context.Context) ([]ModelPrice, error) {
	var out ModelPrices
	status, err := c.rpc.Post(ctx, ModelPricesPath, ModelPricesRequest{}, &out)
	switch {
	case err != nil:
		return nil, err
	case status != http.StatusOK:
		return nil, fmt.Errorf("ai: model prices: %d", status)
	}
	return out.Models, nil
}
