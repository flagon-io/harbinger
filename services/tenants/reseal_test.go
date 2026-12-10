package tenants_test

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/jobs"
	"github.com/flagon-io/harbinger/internal/secretbox"
)

func keySetting(name string) string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return name + ":" + base64.StdEncoding.EncodeToString(raw)
}

func parseKeys(t *testing.T, setting string) *secretbox.Keys {
	t.Helper()
	k, err := secretbox.Parse(setting)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// connection is a workspace's single sign-on connection, as saving one stores it: its secret, and a pending one's
// and a signing key (private_key_jwt's) when pending, sealed by keys with the workspace's and the connection's IDs.
func connection(t *testing.T, a *api, keys *secretbox.Keys, workspace uuid.UUID, pending bool) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	secret := keys.Seal([]byte("the client secret"), workspace[:], id[:])
	var next, key, public []byte
	var issuer, keyID *string
	if pending {
		next = keys.Seal([]byte("the next client secret"), workspace[:], id[:])
		key = keys.Seal([]byte("the private key"), workspace[:], id[:], []byte("private_key_jwt"))
		i, k := "https://next.example", "the key's ID"
		issuer, public, keyID = &i, []byte("the public key"), &k
	}
	err := database.InTenant(t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO tenants.sso_connections (id, issuer, client_id, client_secret,
			pending_issuer, pending_client_id, pending_client_secret, signing_key, signing_public_key, signing_key_id)
			VALUES ($1, 'https://idp.example', 'harbinger', $2, $3, $3, $4, $5, $6, $7)`,
			id, secret, issuer, next, key, public, keyID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func sealedSecrets(t *testing.T, a *api, workspace uuid.UUID) (secret, pending, key []byte) {
	t.Helper()
	err := database.InTenant(t.Context(), a.pool, workspace, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(),
			`SELECT client_secret, pending_client_secret, signing_key FROM tenants.sso_connections`).
			Scan(&secret, &pending, &key)
	})
	if err != nil {
		t.Fatal(err)
	}
	return secret, pending, key
}

// Re-sealing moves a workspace's connection's secrets, its client secret, a pending one and its signing key, onto the
// current key, which alone then opens them; another workspace's are left to its own job; a workspace without a
// connection ends its job.
func TestResealSSOSecrets(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	acme, globex := a.create(uuid.NewV7(), "Acme", slug("acme")), a.create(uuid.NewV7(), "Globex", slug("globex"))
	old, next := keySetting("old"), keySetting("next")
	before := parseKeys(t, old)
	acmeConn := connection(t, a, before, acme.ID.UUID(), true)
	connection(t, a, before, globex.ID.UUID(), false)

	a.svc.WithSecrets(parseKeys(t, next+","+old))
	count, found, err := a.svc.Reseal(t.Context(), acme.ID.UUID())
	if err != nil || !found || count.Resealed != 3 || count.Unopened != 0 {
		t.Fatalf("resealing: %+v %v %v", count, found, err)
	}
	secret, pending, key := sealedSecrets(t, a, acme.ID.UUID())
	after := parseKeys(t, next)
	ws := acme.ID.UUID()
	for want, sealed := range map[string][]byte{"the client secret": secret, "the next client secret": pending} {
		got, err := after.Open(sealed, ws[:], acmeConn[:])
		if err != nil || string(got) != want || secretbox.SealedBy(sealed) != "next" {
			t.Errorf("%q after resealing: %q %v, by %q", want, got, err, secretbox.SealedBy(sealed))
		}
	}
	if got, err := after.Open(key, ws[:], acmeConn[:], []byte("private_key_jwt")); err != nil ||
		string(got) != "the private key" {
		t.Errorf("the signing key after resealing: %q %v", got, err)
	}
	if again, _, err := a.svc.Reseal(t.Context(), acme.ID.UUID()); err != nil || again.Resealed != 0 {
		t.Errorf("resealing again: %+v %v", again, err)
	}
	if theirs, _, _ := sealedSecrets(t, a, globex.ID.UUID()); secretbox.SealedBy(theirs) != "old" {
		t.Error("another workspace's secret was resealed")
	}

	// Globex's own job, as its runner runs it.
	if err := a.svc.ResealJob(t.Context(), globex.ID.UUID()); err != nil {
		t.Fatalf("globex's job: %v", err)
	}
	if theirs, _, _ := sealedSecrets(t, a, globex.ID.UUID()); secretbox.SealedBy(theirs) != "next" {
		t.Errorf("globex's secret after its job: by %q", secretbox.SealedBy(theirs))
	}
	// A workspace without a connection: its job ends.
	none := a.create(uuid.NewV7(), "Initech", slug("initech"))
	if err := a.svc.ResealJob(t.Context(), none.ID.UUID()); !errors.Is(err, jobs.ErrStop) {
		t.Errorf("without a connection: %v, want ErrStop", err)
	}
}
