// Package fields is the one type system every service uses (docs/engineering/objects-and-fields.md): each field
// type's JSON form on the wire, its stored form, its settings and their checks, validation and normalization, its
// plain text, its filter operators, how each compiles to SQL and matches in memory (Field.Condition), and how it
// sorts. A money field, a phone number or a date behaves the same in every app, filter, template, export and event,
// because each is this package's.
//
// An Object is a kind of record, with its own (built-in) fields and the custom fields a workspace adds; a Field is one
// definition. Validate checks a request's values against an object's fields and returns their stored forms, which a
// service keeps in jsonb (custom_fields on its own rows, or a record's fields in the records service). Wire turns a
// stored value back into what the API answers. Store keeps the two tables a service holds for its fields as a
// platform component (Migrations): the typed index of filterable values, and the periods of effective-dated ones.
package fields

import (
	"cmp"
	"slices"
)

// Type is a field's type.
type Type string

// The field types, as the design's table lists them.
const (
	Text        Type = "text"
	LongText    Type = "long_text"
	RichText    Type = "rich_text"
	Number      Type = "number"
	Decimal     Type = "decimal"
	Percentage  Type = "percentage"
	Boolean     Type = "boolean"
	Date        Type = "date"
	DateTime    Type = "datetime"
	Duration    Type = "duration"
	Select      Type = "select"
	MultiSelect Type = "multi_select"
	Email       Type = "email"
	Phone       Type = "phone"
	URL         Type = "url"
	Money       Type = "money"
	Quantity    Type = "quantity"
	Rate        Type = "rate"
	Address     Type = "address"
	GeoPoint    Type = "geo_point"
	Area        Type = "area"
	Reference   Type = "reference"
	Member      Type = "member"
	Team        Type = "team"
	Status      Type = "status"
	Recurrence  Type = "recurrence"
	File        Type = "file"
	Formula     Type = "formula"
	Rollup      Type = "rollup"
)

// Operator is a filter operator: what the filter language may ask of a field of a type.
type Operator string

// The operators.
const (
	Eq             Operator = "eq"
	Neq            Operator = "neq"
	In             Operator = "in"
	NotIn          Operator = "not_in"
	Lt             Operator = "lt"
	Lte            Operator = "lte"
	Gt             Operator = "gt"
	Gte            Operator = "gte"
	Between        Operator = "between"
	Contains       Operator = "contains"
	StartsWith     Operator = "starts_with"
	EndsWith       Operator = "ends_with"
	IsEmpty        Operator = "is_empty"
	IsNotEmpty     Operator = "is_not_empty"
	HasAny         Operator = "has_any"
	HasAll         Operator = "has_all"
	HasNone        Operator = "has_none"
	InLast         Operator = "in_last"
	InNext         Operator = "in_next"
	CurrencyIn     Operator = "currency_in"
	CountryIn      Operator = "country_in"
	RegionIn       Operator = "region_in"
	WithinDistance Operator = "within_distance"
	WithinArea     Operator = "within_area"
	ContainsPoint  Operator = "contains_point"
	Intersects     Operator = "intersects"
	IsMe           Operator = "is_me"
	IsMine         Operator = "is_mine"
	CategoryIn     Operator = "category_in"
	OccursBetween  Operator = "occurs_between"
)

// TypeInfo is what a type is and what it allows: the catalog GET /field-types serves.
type TypeInfo struct {
	Type        Type
	Label       string
	Description string
	// Settings are the settings a field of the type takes, by their JSON names.
	Settings []string
	// Operators are the filter operators a field of the type takes.
	Operators []Operator
	// Sortable: a list can be sorted by it.
	Sortable bool
	// Filterable: a field of it may be marked filterable, its values kept in the typed index table.
	Filterable bool
	// Unique: a field of it may be marked unique.
	Unique bool
	// EffectiveDated: a field of it may keep its value by period.
	EffectiveDated bool
	// Definable: a field of it can be defined now. formula and rollup wait on the expression language, file on the
	// files service: their forms are fixed, and defining one is refused until what it needs exists.
	Definable bool
	// Example is a value of it, on the wire, as JSON.
	Example string
}

var (
	emptiness   = []Operator{IsEmpty, IsNotEmpty}
	comparisons = []Operator{Eq, Neq, In, NotIn, Lt, Lte, Gt, Gte, Between, IsEmpty, IsNotEmpty}
	equality    = []Operator{Eq, Neq, In, NotIn, IsEmpty, IsNotEmpty}
)

func with(base []Operator, more ...Operator) []Operator {
	return append(slices.Clone(more), base...)
}

// catalog is every type, in the design's order.
var catalog = []TypeInfo{
	{Type: Text, Label: "Text", Description: "A line of text: 255 characters unless it says, up to 1,000.",
		Settings: []string{"max_length"}, Operators: with(equality, Contains, StartsWith), Sortable: true,
		Filterable: true, Unique: true, EffectiveDated: true, Definable: true, Example: `"Riverside"`},
	{Type: LongText, Label: "Long text", Description: "Text over several lines, up to 100,000 characters.",
		Settings: []string{"max_length"}, Operators: with(emptiness, Contains), EffectiveDated: true, Definable: true,
		Example: `"Gate code is 4412.\nRing twice."`},
	{Type: RichText, Label: "Rich text", Description: "Formatted text, as CommonMark without raw HTML.",
		Settings: []string{"max_length"}, Operators: with(emptiness, Contains), EffectiveDated: true, Definable: true,
		Example: `"**Gate code** is 4412."`},
	{Type: Number, Label: "Number", Description: "A whole number, at most 9,007,199,254,740,991 either way.",
		Settings: []string{"min", "max"}, Operators: comparisons, Sortable: true, Filterable: true, Unique: true,
		EffectiveDated: true, Definable: true, Example: `42`},
	{Type: Decimal, Label: "Decimal", Description: "A number with places, as a string: never a float.",
		Settings: []string{"scale", "min", "max"}, Operators: comparisons, Sortable: true, Filterable: true,
		Unique: true, EffectiveDated: true, Definable: true, Example: `"1234.50"`},
	{Type: Percentage, Label: "Percentage", Description: `Percentage points as a decimal string: "12.5" is 12.5%.`,
		Settings: []string{"scale", "min", "max"}, Operators: comparisons, Sortable: true, Filterable: true,
		EffectiveDated: true, Definable: true, Example: `"12.5"`},
	{Type: Boolean, Label: "Yes or no", Description: "true or false.", Operators: with(emptiness, Eq),
		Sortable: true, Filterable: true, EffectiveDated: true, Definable: true, Example: `true`},
	{Type: Date, Label: "Date", Description: "A day, with no time zone: 2027-01-04.",
		Settings: []string{"min", "max"}, Operators: with(comparisons, InLast, InNext), Sortable: true,
		Filterable: true, EffectiveDated: true, Definable: true, Example: `"2027-01-04"`},
	{Type: DateTime, Label: "Date and time", Description: "An instant, in RFC 3339, answered in UTC.",
		Settings: []string{"min", "max"}, Operators: with(comparisons, InLast, InNext), Sortable: true,
		Filterable: true, EffectiveDated: true, Definable: true, Example: `"2027-01-04T09:30:00Z"`},
	{Type: Duration, Label: "Duration", Description: "A length of time, in whole seconds.",
		Settings: []string{"min", "max"}, Operators: comparisons, Sortable: true, Filterable: true,
		EffectiveDated: true, Definable: true, Example: `5400`},
	{Type: Select, Label: "Select", Description: "One of a list of options, by its key.",
		Settings: []string{"options"}, Operators: equality, Sortable: true, Filterable: true, EffectiveDated: true,
		Definable: true, Example: `"residential"`},
	{Type: MultiSelect, Label: "Multi-select", Description: "Any of a list of options, by their keys.",
		Settings: []string{"options", "max_selected"}, Operators: with(emptiness, HasAny, HasAll, HasNone),
		Filterable: true, EffectiveDated: true, Definable: true, Example: `["residential", "seasonal"]`},
	{Type: Email, Label: "Email", Description: "An email address; its domain lowercased.",
		Operators: with(equality, Contains, EndsWith), Sortable: true, Filterable: true, Unique: true,
		EffectiveDated: true, Definable: true, Example: `"ada@example.com"`},
	{Type: Phone, Label: "Phone", Description: "A phone number in E.164: + and its digits.",
		Operators: with(equality, StartsWith), Sortable: true, Filterable: true, Unique: true, EffectiveDated: true,
		Definable: true, Example: `"+14155550123"`},
	{Type: URL, Label: "URL", Description: "An absolute http or https URL, up to 2,048 characters.",
		Operators: with(emptiness, Eq, Contains), Filterable: true, Unique: true, EffectiveDated: true,
		Definable: true, Example: `"https://example.com/plans"`},
	{Type: Money, Label: "Money", Description: "An amount, as a decimal string, and its ISO 4217 currency.",
		Settings: []string{"currency", "currencies", "min", "max"}, Operators: with(comparisons, CurrencyIn),
		Sortable: true, Filterable: true, EffectiveDated: true, Definable: true,
		Example: `{"amount": "12.50", "currency": "USD"}`},
	{Type: Quantity, Label: "Quantity", Description: "A value, as a decimal string, and its unit.",
		Settings: []string{"unit", "units", "min", "max"}, Operators: comparisons, Sortable: true, Filterable: true,
		EffectiveDated: true, Definable: true, Example: `{"value": "3.5", "unit": "hour"}`},
	{Type: Rate, Label: "Rate", Description: "An amount per unit: a currency's amount, per hour, per mile.",
		Settings: []string{"currency", "currencies", "per", "min", "max"}, Operators: comparisons, Sortable: true,
		Filterable: true, EffectiveDated: true, Definable: true,
		Example: `{"amount": "45.00", "currency": "USD", "per": "hour"}`},
	{Type: Address, Label: "Address", Description: "A postal address: lines, locality, region, postal code and an " +
		"ISO 3166 country.", Settings: []string{"countries"},
		Operators: with(emptiness, CountryIn, RegionIn, Eq), Sortable: true, EffectiveDated: true, Definable: true,
		Example: `{"lines": ["1 Market St"], "locality": "San Francisco", "region": "CA", "postal_code": "94105", ` +
			`"country": "US"}`},
	{Type: GeoPoint, Label: "Point", Description: "A place on the map: latitude and longitude, named, in WGS 84.",
		Operators: with(emptiness, WithinDistance, WithinArea), Sortable: true, EffectiveDated: true, Definable: true,
		Example: `{"latitude": 37.7937, "longitude": -122.3949}`},
	{Type: Area, Label: "Area", Description: "A territory, as a GeoJSON Polygon or MultiPolygon.",
		Operators: with(emptiness, ContainsPoint, Intersects), EffectiveDated: true, Definable: true,
		Example: `{"type": "Polygon", "coordinates": [[[-122.5, 37.7], [-122.3, 37.7], [-122.3, 37.8], ` +
			`[-122.5, 37.7]]]}`},
	{Type: Reference, Label: "Reference", Description: "One record of an object the field names, by the object's " +
		"key and the record's ID.", Settings: []string{"targets", "on_delete"}, Operators: equality,
		Sortable: true, Filterable: true, EffectiveDated: true, Definable: true,
		Example: `{"object": "custom.project", "id": "rec_01kc2mjksweqhgkcb9mqsmyq4v"}`},
	{Type: Member, Label: "Member", Description: "One of the workspace's members, by their user ID.",
		Operators: with(equality, IsMe), Sortable: true, Filterable: true, EffectiveDated: true, Definable: true,
		Example: `"user_01kc2mjksweqhgkcb9mqsmyq4v"`},
	{Type: Team, Label: "Team", Description: "One of the workspace's teams, by its ID.",
		Operators: with(equality, IsMine), Sortable: true, Filterable: true, EffectiveDated: true, Definable: true,
		Example: `"team_01kc2mjksweqhgkcb9mqsmyq4v"`},
	{Type: Status, Label: "Status", Description: "A stage of a pipeline, by its key: its stages, their " +
		"categories and the moves allowed between them.", Settings: []string{"stages", "transitions", "initial"},
		Operators: with(equality, CategoryIn), Sortable: true, Filterable: true, Definable: true,
		Example: `"in_progress"`},
	{Type: Recurrence, Label: "Recurrence", Description: "A rule (RFC 5545), its first local start and its IANA " +
		"time zone, so 9 o'clock stays 9 o'clock across a change of clocks.",
		Operators: with(emptiness, OccursBetween), Sortable: true, EffectiveDated: true, Definable: true,
		Example: `{"rule": "FREQ=WEEKLY;BYDAY=MO", "starts": "2027-01-04T09:00:00", "zone": "America/Chicago"}`},
	{Type: File, Label: "File", Description: "A file, by its ID: definable once the files service is there.",
		Settings: []string{"accept", "max_size"}, Operators: emptiness, Example: `"file_01kc2mjksweqhgkcb9mqsmyq4v"`},
	{Type: Formula, Label: "Formula", Description: "A value computed from the record's other fields: definable once " +
		"the expression language is there.", Settings: []string{"expression", "result"}, Example: `"1234.50"`},
	{Type: Rollup, Label: "Rollup", Description: "A value computed from related records: definable once the " +
		"expression language is there.", Settings: []string{"source", "aggregate", "field", "result"},
		Example: `3`},
}

// Types is every type, in the design's order.
func Types() []TypeInfo { return slices.Clone(catalog) }

// Info is a type's entry in the catalog.
func Info(t Type) (TypeInfo, bool) {
	i := slices.IndexFunc(catalog, func(ti TypeInfo) bool { return ti.Type == t })
	if i < 0 {
		return TypeInfo{}, false
	}
	return catalog[i], true
}

// Operators are the filter operators a field of t takes, none for a type that isn't one.
func Operators(t Type) []Operator {
	info, _ := Info(t)
	return slices.Clone(info.Operators)
}

// ByPosition orders fields as they're shown: by position, then key.
func ByPosition(a, b Field) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Key, b.Key))
}
