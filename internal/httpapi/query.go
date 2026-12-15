package httpapi

import (
	"context"
	"maps"

	"github.com/danielgtaylor/huma/v2"
)

// QUERY (RFC 10008) is a read that carries its query in the body: safe and idempotent like GET, with a body like POST.
// An object's list takes it (internal/filter), as the playbook's HTTP QUERY sets out
// (https://www.syntaqx.com/docs/requests/http-query).
//
// Huma knows only the methods OpenAPI 3.1 has, and refuses to document any other, so a QUERY operation is registered
// with the least machinery that serves and documents it: RegisterQuery registers it hidden, which routes "QUERY
// <path>" on the API's mux with every middleware and check an operation has (the edge's, its permission's, Huma's
// validation), and documents it beside its path's other operations, under the path item's x-query, the shape OpenAPI
// 3.2's query operation has. Where QUERY can't be sent, a POST with X-HTTP-Method-Override: QUERY is handled exactly
// as one (internal/server), the only override there is.
const (
	// QueryMethod is the QUERY method.
	QueryMethod = "QUERY"
	// MethodOverrideHeader turns a POST into a QUERY, and into nothing else.
	MethodOverrideHeader = "X-HTTP-Method-Override"
	// QueryExtension is where a path item documents its QUERY operation.
	QueryExtension = "x-query"
	// ObjectExtension names, on an object's list operation, the object it lists (internal/filter): the OpenAPI test's
	// house rule finds every object's list by it.
	ObjectExtension = "x-object"
)

// RegisterQuery registers op, a QUERY operation, with handler, and documents it under its path's x-query, checked as
// every operation is as it's added: its summary, description and examples, its security and its permission.
func RegisterQuery[I, O any](api huma.API, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	if op.Method != QueryMethod {
		panic("httpapi: RegisterQuery registers a QUERY operation, not " + op.Method)
	}
	op.Hidden = true
	var registered *huma.Operation
	huma.Register(capturing{API: api, op: &registered}, op, handler)
	documented := *registered
	documented.Hidden = false
	doc := api.OpenAPI()
	for _, add := range doc.OnAddOperation {
		add(doc, &documented)
	}
	if doc.Paths == nil {
		doc.Paths = map[string]*huma.PathItem{}
	}
	item := doc.Paths[op.Path]
	if item == nil {
		item = &huma.PathItem{}
		doc.Paths[op.Path] = item
	}
	if item.Extensions == nil {
		item.Extensions = map[string]any{}
	}
	item.Extensions[QueryExtension] = &documented
}

// QueryOf is the QUERY operation documented on item, or nil.
func QueryOf(item *huma.PathItem) *huma.Operation {
	op, _ := item.Extensions[QueryExtension].(*huma.Operation)
	return op
}

// Object is the Extensions of an object's list operation, naming the object, merged with others (its Permission).
func Object(key string, with ...map[string]any) map[string]any {
	out := map[string]any{ObjectExtension: key}
	for _, w := range with {
		maps.Copy(out, w)
	}
	return out
}

// ObjectOf is the object op lists (Object), or "".
func ObjectOf(op *huma.Operation) string {
	key, _ := op.Extensions[ObjectExtension].(string)
	return key
}

// capturing is an API that keeps the operation Huma registers on its adapter: the operation as Huma built it, its
// parameters, body and responses described.
type capturing struct {
	huma.API
	op **huma.Operation
}

func (c capturing) Adapter() huma.Adapter {
	return capturingAdapter{Adapter: c.API.Adapter(), op: c.op}
}

// Config is the API's own, so the operation is checked as its others are (unknown query parameters refused).
func (c capturing) Config() huma.Config {
	if cp, ok := c.API.(interface{ Config() huma.Config }); ok {
		return cp.Config()
	}
	return huma.Config{}
}

type capturingAdapter struct {
	huma.Adapter
	op **huma.Operation
}

func (a capturingAdapter) Handle(op *huma.Operation, handler func(huma.Context)) {
	*a.op = op
	a.Adapter.Handle(op, handler)
}
