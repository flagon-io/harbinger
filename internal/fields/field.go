package fields

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Field is one field's definition: its key, which never changes, its label, which does, its type and its settings.
type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        Type   `json:"type"`
	Description string `json:"description,omitzero"`
	// Required: a create must give it, and a change can't clear it.
	Required bool `json:"required,omitzero"`
	// Unique: no two records of the object share its value, trashed ones included.
	Unique bool `json:"unique,omitzero"`
	// Filterable: its values are kept in the typed index table, so lists filter and sort by it.
	Filterable bool `json:"filterable,omitzero"`
	// Restricted: read and changed only by whoever holds its own permissions, <object>.<field>:read and :edit
	// (docs/engineering/permissions.md#the-field-level): owners, admins unless OwnersOnly, and roles granted them.
	Restricted bool `json:"restricted,omitzero"`
	// OwnersOnly: a restricted field admins don't hold by their role, only owners and roles granted it.
	OwnersOnly bool `json:"owners_only,omitzero"`
	// Sensitive: never in events, logs, analytics or history.
	Sensitive bool `json:"sensitive,omitzero"`
	// EffectiveDated: its value is kept by period, never on the row.
	EffectiveDated bool     `json:"effective_dated,omitzero"`
	Settings       Settings `json:"settings,omitzero"`
	Position       int      `json:"position,omitzero"`
	Archived       bool     `json:"archived,omitzero"`
}

// Settings are a field's type-specific settings: each type takes those its TypeInfo lists, and no others.
type Settings struct {
	// MaxLength is the most characters a text, long_text or rich_text field takes.
	MaxLength int `json:"max_length,omitzero"`
	// Min and Max bound a value, in its type's own form: a decimal string for the numbers, money's and quantity's
	// amounts, and durations in seconds; a date or an RFC 3339 time for dates and times.
	Min string `json:"min,omitzero"`
	Max string `json:"max,omitzero"`
	// Scale is how many places a decimal or a percentage keeps, 0 to 10; nil keeps what's given, up to 10.
	Scale *int `json:"scale,omitzero"`
	// Options are a select's or a multi-select's.
	Options     []Option `json:"options,omitzero"`
	MaxSelected int      `json:"max_selected,omitzero"`
	// Currency fixes a money or rate field's currency; Currencies lists those it allows. Neither: any.
	Currency   string   `json:"currency,omitzero"`
	Currencies []string `json:"currencies,omitzero"`
	// Unit fixes a quantity's unit; Units lists those it allows. Neither: any.
	Unit  string   `json:"unit,omitzero"`
	Units []string `json:"units,omitzero"`
	// Per lists the units a rate may be per. None: any.
	Per []string `json:"per,omitzero"`
	// Countries lists the countries an address may be in (ISO 3166-1 alpha-2). None: any.
	Countries []string `json:"countries,omitzero"`
	// Targets are the objects a reference may point at, by key; OnDelete what happens to it when its target is
	// deleted: clear (the default) or restrict.
	Targets  []string `json:"targets,omitzero"`
	OnDelete string   `json:"on_delete,omitzero"`
	// Stages are a status's, in order; Transitions the moves allowed from each stage (none: any move); Initial the
	// stage a record starts in when its create doesn't say.
	Stages      []Stage             `json:"stages,omitzero"`
	Transitions map[string][]string `json:"transitions,omitzero"`
	Initial     string              `json:"initial,omitzero"`
	// Accept and MaxSize are a file's: the media types it takes and its largest size, in bytes.
	Accept  []string `json:"accept,omitzero"`
	MaxSize int64    `json:"max_size,omitzero"`
	// Expression and Result are a formula's; Source, Aggregate, Field and Result a rollup's.
	Expression string `json:"expression,omitzero"`
	Result     Type   `json:"result,omitzero"`
	Source     string `json:"source,omitzero"`
	Aggregate  string `json:"aggregate,omitzero"`
	Field      string `json:"field,omitzero"`
}

// Option is one of a select's options: its key is what's stored, its label what's shown.
type Option struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Color    string `json:"color,omitzero"`
	Archived bool   `json:"archived,omitzero"`
}

// Stage is one of a status's stages, in a category: not_started, in_progress, done or abandoned.
type Stage struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Archived bool   `json:"archived,omitzero"`
}

// Object is a kind of record: its key (<namespace>.<name>), which never changes, its labels, its built-in fields and
// the custom fields a workspace adds to it.
type Object struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	PluralLabel string `json:"plural_label"`
	Description string `json:"description,omitzero"`
	// Owner is who defines it: an app's key for an app's object, "workspace" for a workspace's custom object.
	Owner string `json:"owner"`
	// Prefix is its records' IDs' TypeID prefix: an app's own, from internal/typeid; "rec" for records'.
	Prefix string `json:"prefix"`
	// DisplayField names a record: the key of one of its fields.
	DisplayField string `json:"display_field,omitzero"`
	// CustomFields: a workspace may add fields to it.
	CustomFields bool `json:"custom_fields"`
	// Numbering is the format of its records' numbers, when they have them.
	Numbering *Numbering `json:"numbering,omitzero"`
	// Fields are its built-in fields: an app's columns. A custom object has none.
	Fields []Field `json:"fields"`
	// Custom are the fields defined for it in the workspace: its custom fields, or all of a custom object's.
	Custom   []Field `json:"custom"`
	Archived bool    `json:"archived,omitzero"`
}

// Numbering is the format of an object's records' numbers (internal/sequence).
type Numbering struct {
	Format  string `json:"format"`
	Gapless bool   `json:"gapless,omitzero"`
}

// Records is the storage of every object whose records the records service keeps, and their IDs' prefix.
const Records = "rec"

// Workspace is the owner of a workspace's own definitions.
const Workspace = "workspace"

// CustomNamespace is the namespace of a workspace's own objects: custom.project.
const CustomNamespace = "custom"

// Reserved are the namespaces no app may take: the core's own nouns, and custom.
var Reserved = []string{CustomNamespace, "record", "object", "field", "configuration", "workspace", "user", "app",
	"association"}

var (
	nameRE   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	objectRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}$`)
)

// ValidName reports whether s is a key's part: a lowercase letter, then up to 39 lowercase letters, digits and
// underscores.
func ValidName(s string) bool { return nameRE.MatchString(s) }

// ValidObjectKey reports whether key is an object's: <namespace>.<name>.
func ValidObjectKey(key string) bool { return objectRE.MatchString(key) }

// Namespace is an object key's namespace: custom, for custom.project.
func Namespace(key string) string {
	ns, _, _ := strings.Cut(key, ".")
	return ns
}

// The limits on definitions (the design's limits).
const (
	MaxLabel          = 100
	MaxDescription    = 1000
	MaxOptions        = 500
	MaxStages         = 50
	MaxSelectedLimit  = 100
	MaxTextLength     = 1000
	MaxLongTextLength = 100000
	MaxScale          = 10
	defaultTextLength = 255
)

// Problem is one thing wrong, at a dot path (settings.options.2.key), and what: the end of a sentence the API
// finishes ("must be at most 1,000").
type Problem struct {
	Path    string
	Message string
}

// Problems are everything wrong with a definition or a set of values. Its Error is the first's.
type Problems []Problem //nolint:errname,recvcheck // read as fields.Problems where it's used; add appends, through a pointer

func (ps Problems) Error() string {
	if len(ps) == 0 {
		return "no problems"
	}
	return ps[0].Path + " " + ps[0].Message
}

func (ps *Problems) add(path, format string, args ...any) {
	*ps = append(*ps, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// Check reports what's wrong with the definition itself, or nil: its key, label, type, flags and settings. Whether
// its key is free on its object, and whether a reference's targets exist, are the registry's to check.
func (f Field) Check() error {
	var ps Problems
	if !ValidName(f.Key) {
		ps.add("key", "must be a lowercase letter, then up to 39 lowercase letters, digits and underscores")
	}
	checkLabel(&ps, "label", f.Label)
	if utf8.RuneCountInString(f.Description) > MaxDescription {
		ps.add("description", "must be at most %d characters", MaxDescription)
	}
	info, ok := Info(f.Type)
	switch {
	case !ok:
		ps.add("type", "must be one of the field types (GET /field-types)")
		return ps
	case !info.Definable:
		ps.add("type", "can't be defined yet: %s", strings.TrimSuffix(info.Description, "."))
		return ps
	}
	if f.Filterable && !info.Filterable {
		ps.add("filterable", "can't be set on a %s field: search's projection filters it", f.Type)
	}
	if f.Unique && !info.Unique {
		ps.add("unique", "can't be set on a %s field", f.Type)
	}
	if f.EffectiveDated && !info.EffectiveDated {
		ps.add("effective_dated", "can't be set on a %s field", f.Type)
	}
	if f.EffectiveDated && (f.Filterable || f.Unique) {
		ps.add("effective_dated", "can't be set on a filterable or unique field yet")
	}
	if f.OwnersOnly && !f.Restricted {
		ps.add("owners_only", "can only be set on a restricted field")
	}
	checkSettings(&ps, f, info)
	if len(ps) > 0 {
		return ps
	}
	return nil
}

func checkLabel(ps *Problems, path, label string) {
	n := utf8.RuneCountInString(strings.TrimSpace(label))
	switch {
	case n == 0:
		ps.add(path, "is required")
	case n > MaxLabel:
		ps.add(path, "must be at most %d characters", MaxLabel)
	}
}

// settingNames are the settings' JSON names, set on s: those the type must take.
func settingNames(s Settings) []string {
	var names []string
	add := func(name string, set bool) {
		if set {
			names = append(names, name)
		}
	}
	add("max_length", s.MaxLength != 0)
	add("min", s.Min != "")
	add("max", s.Max != "")
	add("scale", s.Scale != nil)
	add("options", len(s.Options) > 0)
	add("max_selected", s.MaxSelected != 0)
	add("currency", s.Currency != "")
	add("currencies", len(s.Currencies) > 0)
	add("unit", s.Unit != "")
	add("units", len(s.Units) > 0)
	add("per", len(s.Per) > 0)
	add("countries", len(s.Countries) > 0)
	add("targets", len(s.Targets) > 0)
	add("on_delete", s.OnDelete != "")
	add("stages", len(s.Stages) > 0)
	add("transitions", len(s.Transitions) > 0)
	add("initial", s.Initial != "")
	add("accept", len(s.Accept) > 0)
	add("max_size", s.MaxSize != 0)
	add("expression", s.Expression != "")
	add("result", s.Result != "")
	add("source", s.Source != "")
	add("aggregate", s.Aggregate != "")
	add("field", s.Field != "")
	return names
}

func checkSettings(ps *Problems, f Field, info TypeInfo) {
	s := f.Settings
	for _, name := range settingNames(s) {
		if !slices.Contains(info.Settings, name) {
			ps.add("settings."+name, "isn't a setting of a %s field", f.Type)
		}
	}
	if s.MaxLength != 0 {
		limit := MaxLongTextLength
		if f.Type == Text {
			limit = MaxTextLength
		}
		if s.MaxLength < 1 || s.MaxLength > limit {
			ps.add("settings.max_length", "must be from 1 to %d", limit)
		}
	}
	if s.Scale != nil && (*s.Scale < 0 || *s.Scale > MaxScale) {
		ps.add("settings.scale", "must be from 0 to %d", MaxScale)
	}
	checkBounds(ps, f)
	checkOptions(ps, f)
	if s.MaxSelected != 0 && (s.MaxSelected < 1 || s.MaxSelected > MaxSelectedLimit) {
		ps.add("settings.max_selected", "must be from 1 to %d", MaxSelectedLimit)
	}
	if s.Currency != "" && len(s.Currencies) > 0 {
		ps.add("settings.currencies", "can't be set beside a currency")
	}
	for i, c := range append([]string{s.Currency}, s.Currencies...) {
		if c == "" && i == 0 {
			continue
		}
		if _, ok := currencyScale(c); !ok {
			ps.add("settings.currency", "must be ISO 4217 currency codes, such as USD")
			break
		}
	}
	if s.Unit != "" && len(s.Units) > 0 {
		ps.add("settings.units", "can't be set beside a unit")
	}
	for _, u := range append(append([]string{s.Unit}, s.Units...), s.Per...) {
		if _, ok := units[u]; !ok && u != "" {
			ps.add("settings.unit", "must be units from the catalog, such as hour or kilogram")
			break
		}
	}
	for _, c := range s.Countries {
		if !isCountry(c) {
			ps.add("settings.countries", "must be ISO 3166-1 alpha-2 country codes, such as US")
			break
		}
	}
	if f.Type == Reference {
		if len(s.Targets) == 0 {
			ps.add("settings.targets", "is required: the objects a reference may point at")
		}
		for _, t := range s.Targets {
			if !ValidObjectKey(t) {
				ps.add("settings.targets", "must be objects' keys, such as custom.project")
				break
			}
		}
		if s.OnDelete != "" && s.OnDelete != "clear" && s.OnDelete != "restrict" {
			ps.add("settings.on_delete", "must be clear or restrict")
		}
	}
	if f.Type == Status {
		checkStages(ps, s)
	}
}

func checkBounds(ps *Problems, f Field) {
	s := f.Settings
	parse := func(path, v string) any {
		if v == "" {
			return nil
		}
		switch f.Type {
		case Date:
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				ps.add(path, "must be a date, such as 2027-01-04")
				return nil
			}
			return t
		case DateTime:
			t, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				ps.add(path, "must be a date and time, such as 2027-01-04T09:30:00Z")
				return nil
			}
			return t
		default: // a number's
		}
		r, ok := new(big.Rat).SetString(v)
		if !ok || !decimalRE.MatchString(v) {
			ps.add(path, "must be a number, as a decimal string")
			return nil
		}
		return r
	}
	lo, hi := parse("settings.min", s.Min), parse("settings.max", s.Max)
	switch lo := lo.(type) {
	case time.Time:
		if hi, ok := hi.(time.Time); ok && hi.Before(lo) {
			ps.add("settings.max", "must be after min")
		}
	case *big.Rat:
		if hi, ok := hi.(*big.Rat); ok && hi.Cmp(lo) < 0 {
			ps.add("settings.max", "must be at least min")
		}
	}
}

func checkOptions(ps *Problems, f Field) {
	if f.Type != Select && f.Type != MultiSelect {
		return
	}
	opts := f.Settings.Options
	switch {
	case len(opts) == 0:
		ps.add("settings.options", "is required: at least one option")
	case len(opts) > MaxOptions:
		ps.add("settings.options", "must have at most %d options", MaxOptions)
	}
	seen := map[string]bool{}
	for i, o := range opts {
		path := fmt.Sprintf("settings.options.%d", i)
		if !ValidName(o.Key) {
			ps.add(path+".key", "must be a lowercase letter, then up to 39 lowercase letters, digits and underscores")
		}
		if seen[o.Key] {
			ps.add(path+".key", "is another option's key")
		}
		seen[o.Key] = true
		checkLabel(ps, path+".label", o.Label)
	}
}

// Categories are a status's stages' categories.
var Categories = []string{"not_started", "in_progress", "done", "abandoned"}

func checkStages(ps *Problems, s Settings) {
	switch {
	case len(s.Stages) == 0:
		ps.add("settings.stages", "is required: at least one stage")
	case len(s.Stages) > MaxStages:
		ps.add("settings.stages", "must have at most %d stages", MaxStages)
	}
	keys := map[string]bool{}
	for i, st := range s.Stages {
		path := fmt.Sprintf("settings.stages.%d", i)
		if !ValidName(st.Key) {
			ps.add(path+".key", "must be a lowercase letter, then up to 39 lowercase letters, digits and underscores")
		}
		if keys[st.Key] {
			ps.add(path+".key", "is another stage's key")
		}
		keys[st.Key] = true
		checkLabel(ps, path+".label", st.Label)
		if !slices.Contains(Categories, st.Category) {
			ps.add(path+".category", "must be one of %s", strings.Join(Categories, ", "))
		}
	}
	for from, tos := range s.Transitions {
		if !keys[from] {
			ps.add("settings.transitions", "names a stage that isn't one: %s", from)
			continue
		}
		for _, to := range tos {
			if !keys[to] {
				ps.add("settings.transitions", "names a stage that isn't one: %s", to)
			}
		}
	}
	if s.Initial != "" && !keys[s.Initial] {
		ps.add("settings.initial", "must be one of the stages")
	}
}

// CheckChange reports what's wrong with changing a field from before to after: never its key, its type or whether
// it's dated, which change what's stored. Options and stages may be added, archived and relabelled, never removed:
// values may hold their keys.
func CheckChange(before, after Field) error {
	var ps Problems
	if after.Key != before.Key {
		ps.add("key", "can't change: make a new field")
	}
	if after.Type != before.Type {
		ps.add("type", "can't change: make a new field, convert its values, then archive this one")
	}
	if after.EffectiveDated != before.EffectiveDated {
		ps.add("effective_dated", "can't change: make a new field")
	}
	// The index table holds a field's values only while it's filterable or unique, written with each record: turned
	// on later, the records already there would have none, and a uniqueness or a filter would miss them; turned off,
	// their rows would go on refusing duplicates. Both wait on a job that projects and clears a field's values.
	if after.Unique != before.Unique {
		ps.add("unique", "can't change yet: make a new field")
	}
	if after.Filterable != before.Filterable {
		ps.add("filterable", "can't change yet: make a new field")
	}
	for _, o := range before.Settings.Options {
		if !slices.ContainsFunc(after.Settings.Options, func(n Option) bool { return n.Key == o.Key }) {
			ps.add("settings.options", "can't drop an option (%s): archive it instead", o.Key)
		}
	}
	for _, st := range before.Settings.Stages {
		if !slices.ContainsFunc(after.Settings.Stages, func(n Stage) bool { return n.Key == st.Key }) {
			ps.add("settings.stages", "can't drop a stage (%s): archive it instead", st.Key)
		}
	}
	if len(ps) > 0 {
		return ps
	}
	return after.Check()
}

// Check reports what's wrong with an object's own definition: its key, labels, display field and numbering,
// and each of its built-in fields. fieldOK says whether a key names one of its fields, for its display field.
func (o Object) Check(fieldOK func(key string) bool) error {
	var ps Problems
	if !ValidObjectKey(o.Key) {
		ps.add("key", "must be a namespace and a name, each a lowercase letter then up to 39 lowercase letters, "+
			"digits and underscores, joined by a dot: custom.project")
	}
	checkLabel(&ps, "label", o.Label)
	checkLabel(&ps, "plural_label", o.PluralLabel)
	if utf8.RuneCountInString(o.Description) > MaxDescription {
		ps.add("description", "must be at most %d characters", MaxDescription)
	}
	if o.DisplayField != "" && fieldOK != nil && !fieldOK(o.DisplayField) {
		ps.add("display_field", "must be one of its fields")
	}
	if o.Numbering != nil {
		if err := CheckFormat(o.Numbering.Format); err != nil {
			ps.add("numbering.format", "%s", err.Error())
		}
	}
	for i, f := range o.Fields {
		if err := f.Check(); err != nil {
			for _, p := range err.(Problems) { //nolint:errorlint,forcetypeassert // Check returns Problems or nil
				ps.add(fmt.Sprintf("fields.%d.%s", i, p.Path), "%s", p.Message)
			}
		}
	}
	if len(ps) > 0 {
		return ps
	}
	return nil
}

// Field is the field of o with key, built-in or custom, archived or not.
func (o Object) Field(key string) (Field, bool) {
	for _, list := range [][]Field{o.Fields, o.Custom} {
		if i := slices.IndexFunc(list, func(f Field) bool { return f.Key == key }); i >= 0 {
			return list[i], true
		}
	}
	return Field{}, false
}

// formatRE is a number's format: literal text and the tokens {n}, {n:width}, {yyyy}, {yy} and {mm}.
var formatRE = regexp.MustCompile(`\{[^}]*\}`)

// CheckFormat reports what's wrong with a numbering format, or nil: at most 40 characters, with {n} or {n:width}
// (width 1 to 18) exactly once, and no other token than {yyyy}, {yy} and {mm}.
func CheckFormat(format string) error {
	if format == "" || utf8.RuneCountInString(format) > 40 {
		return errors.New("must be 1 to 40 characters")
	}
	counters := 0
	for _, tok := range formatRE.FindAllString(format, -1) {
		switch {
		case tok == "{n}":
			counters++
		case strings.HasPrefix(tok, "{n:"):
			var w int
			if _, err := fmt.Sscanf(tok, "{n:%d}", &w); err != nil || w < 1 || w > 18 ||
				tok != fmt.Sprintf("{n:%d}", w) {
				return errors.New("must pad {n} to a width from 1 to 18, as {n:5}")
			}
			counters++
		case tok == "{yyyy}", tok == "{yy}", tok == "{mm}":
		default:
			return errors.New("must use only the tokens {n}, {n:width}, {yyyy}, {yy} and {mm}")
		}
	}
	if counters != 1 {
		return errors.New("must have the counter, {n} or {n:width}, exactly once")
	}
	if strings.ContainsAny(formatRE.ReplaceAllString(format, ""), "{}") {
		return errors.New("must close every token's braces")
	}
	return nil
}
