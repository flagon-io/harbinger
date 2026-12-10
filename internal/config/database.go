package config

import "fmt"

// Database is a service's database of its own: the app role's connection, which its requests query through
// (<NAME>_DATABASE_URL, a pooler in transaction mode or Postgres itself), and the owner's, straight to Postgres, for its
// migrations and anything else needing a session (<NAME>_DATABASE_OWNER_URL). Secrets, never printed.
type Database struct {
	URL, OwnerURL string
}

// ServiceDatabase reads the database the named service has of its own, and false when it has none and uses the
// install's shared one (DATABASE_URL, DATABASE_OWNER_URL). The two settings go together: one without the other is an
// error, so a service is never migrated in one database and queried in another.
func ServiceDatabase(getenv func(string) string, service string) (Database, bool, error) {
	urlKey, ownerKey := ServiceSetting(service, "DATABASE_URL"), ServiceSetting(service, "DATABASE_OWNER_URL")
	db := Database{URL: getenv(urlKey), OwnerURL: getenv(ownerKey)}
	switch {
	case db.URL == "" && db.OwnerURL == "":
		return Database{}, false, nil
	case db.URL == "":
		return Database{}, false, fmt.Errorf("%s is set without %s: a service with a database of its own needs "+
			"both, the app role's connection (pooled or direct) and the owner's (direct)", ownerKey, urlKey)
	case db.OwnerURL == "":
		return Database{}, false, fmt.Errorf("%s is set without %s: a service with a database of its own needs "+
			"both, the app role's connection (pooled or direct) and the owner's (direct), which migrates it",
			urlKey, ownerKey)
	}
	return db, true, nil
}
