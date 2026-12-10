package fields

import (
	"github.com/danielgtaylor/huma/v2"
)

// The definitions' types are the API's bodies too (services/objects): each gives the OpenAPI document an example and a
// description, so a field's definition reads the same in a request, a response and an app's manifest.

// TransformSchema implements huma.SchemaTransformer.
func (Field) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A field's definition: its key, which never changes, its label, its type (GET /field-types), " +
		"its flags and its type's settings."
	s.Examples = []any{map[string]any{"key": "budget", "label": "Budget", "type": "money", "filterable": true,
		"settings": map[string]any{"currency": "USD"}}}
	return s
}

// TransformSchema implements huma.SchemaTransformer.
func (Settings) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "The type's settings: each type takes those GET /field-types lists for it, and no others."
	s.Examples = []any{map[string]any{"currency": "USD", "min": "0"}}
	return s
}

// TransformSchema implements huma.SchemaTransformer.
func (Option) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "One of a select's options: its key is what's kept, its label what's shown."
	s.Examples = []any{map[string]any{"key": "residential", "label": "Residential", "color": "green"}}
	return s
}

// TransformSchema implements huma.SchemaTransformer.
func (StatusStage) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "One of a status's stages, in a category: not_started, in_progress, done or abandoned."
	s.Examples = []any{map[string]any{"key": "active", "label": "Active", "category": "in_progress"}}
	return s
}

// TransformSchema implements huma.SchemaTransformer.
func (Numbering) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "The format of the object's records' numbers: literal text and {n}, {n:width}, {yyyy}, {yy} " +
		"and {mm}; gapless numbers are taken in the record's own transaction."
	s.Examples = []any{map[string]any{"format": "PRJ-{yyyy}-{n:5}", "gapless": false}}
	return s
}
