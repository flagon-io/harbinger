package seed

import (
	"bytes"
	"encoding/json"
)

//go:generate go run gen.go

// JSONPath is where www's copy of the accounts is, from the repository's root: what its sign-in menu offers.
const JSONPath = "web/app/lib/seeded-accounts.json"

// menuAccount is an account as www's sign-in menu shows it.
type menuAccount struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Holds    string `json:"holds"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// JSON is www's copy of accounts (JSONPath), written by go generate, which a test keeps in step with Accounts.
func JSON(accounts []Account) []byte {
	menu := make([]menuAccount, 0, len(accounts))
	for _, a := range accounts {
		menu = append(menu, menuAccount{Name: a.Name, Kind: a.Kind, Holds: Holds(a), Email: a.Email,
			Password: a.Password})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Generated string        `json:"generated"`
		Accounts  []menuAccount `json:"accounts"`
	}{"by go generate ./internal/seed, from internal/seed/seed.go: change it there, never here", menu}); err != nil {
		panic(err) // strings alone: they always encode
	}
	return buf.Bytes()
}
