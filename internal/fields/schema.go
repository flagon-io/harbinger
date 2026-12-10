package fields

import (
	"github.com/flagon-io/harbinger/internal/typeid"
)

// JSONSchema is a field's value on the wire as JSON Schema (2020-12), null included: what an integration platform
// reads to draw a form, and what GET /field-types shows of each type. prefix names each object's records' prefix.
func JSONSchema(f Field, prefix func(object string) string) map[string]any {
	s := f.Settings
	decimalString := map[string]any{"type": "string", "pattern": `^-?[0-9]+(\.[0-9]+)?$`}
	var v map[string]any
	switch f.Type {
	case Text, LongText, RichText:
		limit := s.MaxLength
		if limit == 0 {
			limit = MaxLongTextLength
			if f.Type == Text {
				limit = defaultTextLength
			}
		}
		v = map[string]any{"type": "string", "maxLength": limit}
	case Number:
		v = map[string]any{"type": "integer", "minimum": -maxSafe, "maximum": maxSafe}
	case Duration:
		v = map[string]any{"type": "integer", "minimum": 0, "maximum": maxSafe}
	case Decimal, Percentage:
		v = decimalString
	case Boolean:
		v = map[string]any{"type": "boolean"}
	case Date:
		v = map[string]any{"type": "string", "format": "date"}
	case DateTime:
		v = map[string]any{"type": "string", "format": "date-time"}
	case Select, Status:
		keys := []any{}
		for _, o := range s.Options {
			if !o.Archived {
				keys = append(keys, o.Key)
			}
		}
		for _, st := range s.Stages {
			if !st.Archived {
				keys = append(keys, st.Key)
			}
		}
		v = map[string]any{"type": "string", "enum": keys}
	case MultiSelect:
		keys := []any{}
		for _, o := range s.Options {
			if !o.Archived {
				keys = append(keys, o.Key)
			}
		}
		v = map[string]any{"type": "array", "uniqueItems": true, "items": map[string]any{"type": "string", "enum": keys}}
	case Email:
		v = map[string]any{"type": "string", "format": "email", "maxLength": 254}
	case Phone:
		v = map[string]any{"type": "string", "pattern": phoneRE.String()}
	case URL:
		v = map[string]any{"type": "string", "format": "uri", "maxLength": 2048}
	case Money, Rate:
		props := map[string]any{"amount": decimalString, "currency": map[string]any{"type": "string", "pattern": "^[A-Z]{3}$"}}
		required := []any{"amount", "currency"}
		if f.Type == Rate {
			props["per"] = map[string]any{"type": "string"}
			required = append(required, "per")
		}
		v = map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	case Quantity:
		v = map[string]any{"type": "object", "properties": map[string]any{"value": decimalString,
			"unit": map[string]any{"type": "string"}}, "required": []any{"value", "unit"}, "additionalProperties": false}
	case Address:
		str := map[string]any{"type": "string"}
		v = map[string]any{"type": "object", "properties": map[string]any{
			"lines": map[string]any{"type": "array", "maxItems": 4, "items": str}, "locality": str, "region": str,
			"postal_code": str, "country": map[string]any{"type": "string", "pattern": "^[A-Z]{2}$"}},
			"required": []any{"country"}, "additionalProperties": false}
	case GeoPoint:
		v = map[string]any{"type": "object", "properties": map[string]any{
			"latitude":  map[string]any{"type": "number", "minimum": -90, "maximum": 90},
			"longitude": map[string]any{"type": "number", "minimum": -180, "maximum": 180}},
			"required": []any{"latitude", "longitude"}, "additionalProperties": false}
	case Area:
		v = map[string]any{"type": "object", "properties": map[string]any{
			"type":        map[string]any{"type": "string", "enum": []any{"Polygon", "MultiPolygon"}},
			"coordinates": map[string]any{"type": "array"}},
			"required": []any{"type", "coordinates"}}
	case Reference:
		var ids []any
		for _, t := range s.Targets {
			p := Records
			if prefix != nil {
				p = prefix(t)
			}
			ids = append(ids, map[string]any{"type": "object", "properties": map[string]any{
				"object": map[string]any{"const": t}, "id": map[string]any{"type": "string", "pattern": typeid.Pattern(p)}},
				"required": []any{"object", "id"}, "additionalProperties": false})
		}
		v = map[string]any{"oneOf": ids}
	case Member:
		v = map[string]any{"type": "string", "pattern": typeid.Pattern("user")}
	case Team:
		v = map[string]any{"type": "string", "pattern": typeid.Pattern("team")}
	case File:
		v = map[string]any{"type": "string", "pattern": typeid.Pattern("file")}
	case Recurrence:
		str := map[string]any{"type": "string"}
		v = map[string]any{"type": "object", "properties": map[string]any{"rule": str, "starts": str, "zone": str,
			"except": map[string]any{"type": "array", "items": map[string]any{"type": "string", "format": "date"}}},
			"required": []any{"rule", "starts", "zone"}, "additionalProperties": false}
	default: // formula and rollup: their result's
		v = map[string]any{"readOnly": true}
	}
	v["title"] = f.Label
	if f.Description != "" {
		v["description"] = f.Description
	}
	return map[string]any{"anyOf": []any{v, map[string]any{"type": "null"}}}
}

// ObjectSchema is an object's values, defs, as one JSON Schema object: each live field by its key.
func ObjectSchema(defs []Field, prefix func(object string) string) map[string]any {
	props := map[string]any{}
	required := []any{}
	for _, f := range defs {
		if f.Archived {
			continue
		}
		props[f.Key] = JSONSchema(f, prefix)
		if f.Required {
			required = append(required, f.Key)
		}
	}
	return map[string]any{"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object",
		"properties": props, "required": required, "additionalProperties": false}
}
