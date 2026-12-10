package idempotency

import "testing"

// A kept answer leaves out the fields named, and keeps the rest as they were sent: in their order, byte for byte. One
// that isn't a JSON object is kept whole.
func TestWithout(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body, want string }{
		{"the field left out, the rest in order", `{"z":1,"secret":"s","a":{"b":[1,2]},"m":"x"}`,
			`{"z":1,"a":{"b":[1,2]},"m":"x"}`},
		{"none of them", `{"z":1,"a":2}`, `{"z":1,"a":2}`},
		{"the only field", `{"secret":"s"}`, `{}`},
		{"an array", `[{"secret":"s"}]`, `[{"secret":"s"}]`},
		{"not JSON", `{"secret":`, `{"secret":`},
		{"more after it", `{"secret":"s"} {}`, `{"secret":"s"} {}`},
	} {
		for range 10 {
			if got := string(without([]byte(tc.body), []string{"secret"})); got != tc.want {
				t.Fatalf("%s: %s, want %s", tc.name, got, tc.want)
			}
		}
	}
}
