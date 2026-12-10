package typeid

import (
	"encoding/json/v2"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
)

type vector struct {
	Name   string `json:"name"`
	TypeID string `json:"typeid"`
	Prefix string `json:"prefix"`
	UUID   string `json:"uuid"`
}

func vectors(t *testing.T, file string) []vector {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + file) //nolint:gosec // one of the test's own vector files
	if err != nil {
		t.Fatal(err)
	}
	var v []vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v) == 0 {
		t.Fatalf("%s has no vectors", file)
	}
	return v
}

// The specification's valid vectors decode to their prefix and UUID, and encode back to the same string.
func TestSpecValid(t *testing.T) {
	t.Parallel()
	for _, v := range vectors(t, "valid.json") {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			prefix, u, err := Split(v.TypeID)
			if err != nil {
				t.Fatalf("Split(%q): %v", v.TypeID, err)
			}
			if prefix != v.Prefix || u != uuid.MustParse(v.UUID) {
				t.Errorf("Split(%q) = %q, %s; want %q, %s", v.TypeID, prefix, u, v.Prefix, v.UUID)
			}
			if got := Encode(v.Prefix, uuid.MustParse(v.UUID)); got != v.TypeID {
				t.Errorf("Encode = %q, want %q", got, v.TypeID)
			}
			if v.Prefix != "" {
				if got, err := Decode(v.Prefix, v.TypeID); err != nil || got != uuid.MustParse(v.UUID) {
					t.Errorf("Decode = %s, %v", got, err)
				}
			}
		})
	}
}

// The specification's invalid vectors, and an empty ID or suffix, are refused.
func TestSpecInvalid(t *testing.T) {
	t.Parallel()
	all := append(vectors(t, "invalid.json"), vector{Name: "empty"}, vector{Name: "suffix-empty", TypeID: "prefix_"})
	for _, v := range all {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			if p, u, err := Split(v.TypeID); err == nil {
				t.Errorf("Split(%q) = %q, %s; want an error", v.TypeID, p, u)
			}
			if _, err := Decode("prefix", v.TypeID); err == nil {
				t.Errorf("Decode(prefix, %q) succeeded", v.TypeID)
			}
		})
	}
}

// A UUIDv7 is told from any other UUID, by its version and its variant both.
func TestIsV7(t *testing.T) {
	t.Parallel()
	for range 100 {
		if !IsV7(UserID(uuid.NewV7())) {
			t.Fatal("a UUIDv7 isn't one")
		}
		if IsV7(UserID(uuid.NewV4())) {
			t.Fatal("a UUIDv4 is a v7")
		}
	}
	if IsV7(UserID(uuid.Nil())) || IsV7(UserID(uuid.Max())) {
		t.Error("the nil or max UUID is a v7")
	}
}

// Any UUID survives the round trip through an ID's text, and its text is what the pattern matches.
func TestRoundTrip(t *testing.T) {
	t.Parallel()
	pattern := regexp.MustCompile(Pattern("user"))
	for i := range 2000 {
		u := uuid.NewV7()
		if i%2 == 1 { // any UUID, not only a v7
			u = uuid.NewV4()
		}
		id := UserID(u)
		text, err := id.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		if !pattern.Match(text) {
			t.Fatalf("%s doesn't match %s", text, pattern)
		}
		var back UserID
		if err := back.UnmarshalText(text); err != nil || back != id {
			t.Fatalf("UnmarshalText(%s) = %s, %v", text, uuid.UUID(back), err)
		}
	}
	for _, u := range []uuid.UUID{uuid.Nil(), uuid.Max()} {
		if back, err := Parse[UserID](UserID(u).String()); err != nil || back.UUID() != u {
			t.Errorf("Parse(%s) = %s, %v", UserID(u), back.UUID(), err)
		}
	}
}

// A known UUIDv7 and its TypeID.
func TestKnownID(t *testing.T) {
	t.Parallel()
	u := uuid.MustParse("01932c6c-7616-7590-a8db-cb4b0e4d1c8a")
	if got := UserID(u).String(); got != "user_01jcp6rxgpep8ahpyb9c74t74a" {
		t.Errorf("UserID = %s", got)
	}
}

// An ID of another type, a bare UUID, or a TypeID with its prefix in another case is refused, with a message that
// says what's wanted.
func TestWrongType(t *testing.T) {
	t.Parallel()
	u := uuid.NewV7()
	for _, s := range []string{
		WorkspaceID(u).String(),
		u.String(),
		Encode("", u),
		"USER_" + Encode("", u),
		"user_" + Encode("", u) + "0",
		"users_" + Encode("", u),
	} {
		var id UserID
		err := id.UnmarshalText([]byte(s))
		if err == nil {
			t.Errorf("UnmarshalText(%q) succeeded", s)
			continue
		}
		if want := "must be an ID starting user_, such as " + Example("user"); err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
	var id InvitationID
	if err := id.UnmarshalText(nil); err == nil || err.Error() != "must be an ID starting invite_, such as "+Example("invite") {
		t.Errorf("error = %v", err)
	}
}

// IDs marshal as JSON strings with their prefix, as map keys too, and a null pointer stays null.
func TestJSON(t *testing.T) {
	t.Parallel()
	u := uuid.NewV7()
	type body struct {
		ID    WorkspaceID            `json:"id"`
		Users []UserID               `json:"users"`
		By    *UserID                `json:"by"`
		Names map[TeamID]string      `json:"names"`
		Empty map[WorkspaceID]string `json:"empty"`
	}
	raw, err := json.Marshal(body{ID: WorkspaceID(u), Users: []UserID{UserID(u)}, Names: map[TeamID]string{TeamID(u): "x"}})
	if err != nil {
		t.Fatal(err)
	}
	suffix := Encode("", u)
	want := `{"id":"workspace_` + suffix + `","users":["user_` + suffix + `"],"by":null,"names":{"team_` + suffix +
		`":"x"},"empty":{}}`
	if string(raw) != want {
		t.Fatalf("got %s\nwant %s", raw, want)
	}
	var back body
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID.UUID() != u || back.Users[0].UUID() != u || back.Names[TeamID(u)] != "x" {
		t.Errorf("unmarshalled %+v", back)
	}
	if err := json.Unmarshal([]byte(`{"id":"user_`+suffix+`"}`), &back); err == nil {
		t.Error("unmarshalled a user ID as a workspace's")
	}
}

// The schema is a string with the type's pattern, its length and an example that matches it.
func TestSchema(t *testing.T) {
	t.Parallel()
	s := TeamID{}.Schema(nil)
	if s.Type != "string" || s.Pattern != Pattern("team") {
		t.Errorf("schema = %+v", s)
	}
	var example string
	if len(s.Examples) == 1 {
		example, _ = s.Examples[0].(string)
	}
	if !regexp.MustCompile(s.Pattern).MatchString(example) {
		t.Errorf("examples = %v", s.Examples)
	}
	if !regexp.MustCompile(AnyPattern).MatchString(example) ||
		!regexp.MustCompile(AnyPattern).MatchString(Example("installreq")) {
		t.Error("AnyPattern refuses an ID")
	}
}

// Every kind's prefix (prefixes.go) is listed in Types, and each prefix is given out once: two types never share one.
// Each is one the specification allows, short, and lowercase letters alone.
func TestPrefixesAreRegisteredOnce(t *testing.T) {
	t.Parallel()
	file, err := parser.ParseFile(token.NewFileSet(), "prefixes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "prefix" || fn.Recv == nil {
			return true
		}
		ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
		if !ok {
			t.Fatalf("%s's prefix isn't a return", fn.Recv.List[0].Type)
		}
		lit, ok := ret.Results[0].(*ast.BasicLit)
		if !ok {
			t.Fatalf("%s's prefix isn't a literal", fn.Recv.List[0].Type)
		}
		p, _ := strconv.Unquote(lit.Value)
		if slices.Contains(kinds, p) {
			t.Errorf("prefix %q is given to two kinds", p)
		}
		kinds = append(kinds, p)
		return true
	})
	listed := make([]string, 0, len(Types))
	for _, typ := range Types {
		if slices.Contains(listed, typ.Prefix) {
			t.Errorf("prefix %q is listed twice", typ.Prefix)
		}
		if !regexp.MustCompile(`^[a-z]{2,12}$`).MatchString(typ.Prefix) || !validPrefix(typ.Prefix) {
			t.Errorf("prefix %q isn't short lowercase letters", typ.Prefix)
		}
		if typ.Identifies == "" {
			t.Errorf("prefix %q doesn't say what it identifies", typ.Prefix)
		}
		listed = append(listed, typ.Prefix)
	}
	slices.Sort(kinds)
	slices.Sort(listed)
	if !slices.Equal(kinds, listed) {
		t.Errorf("kinds' prefixes %v aren't those listed in Types %v", kinds, listed)
	}
}

// In a query an ID is the UUID it's stored as, and a uuid column reads back into one; a null is refused.
func TestUUIDValueAndScan(t *testing.T) {
	t.Parallel()
	u := uuid.NewV7()
	v, err := UserID(u).UUIDValue()
	if err != nil || !v.Valid || v.Bytes != [16]byte(u) {
		t.Errorf("UUIDValue: %v, %v, want %s", v, err, u)
	}
	var id UserID
	if err := id.ScanUUID(v); err != nil || id.UUID() != u {
		t.Errorf("ScanUUID: %s, %v, want %s", id, err, u)
	}
	if err := id.ScanUUID(pgtype.UUID{}); err == nil {
		t.Error("ScanUUID took a null")
	}
}
