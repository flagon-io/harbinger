package tenants

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	tenantsclient "github.com/flagon-io/harbinger/services/tenants/client"
)

// MaxTokenLifetimeDays is the longest a workspace's maximum token lifetime may be, in days: as long as any token may
// be made to work (AccessTokenMaxExpiry).
const MaxTokenLifetimeDays = 366

// A workspace's maximum token lifetime (docs/engineering/workspaces.md#maximum-token-lifetime) is kept as a Postgres
// interval of whole days (tenants.workspaces.max_token_lifetime), null for none.

// lifetime is a workspace's maximum token lifetime as auth holds it: zero for none.
func lifetime(iv pgtype.Interval) time.Duration {
	if !iv.Valid {
		return 0
	}
	return tenantsclient.Days(int(iv.Days))
}

// lifetimeDaysOf is a workspace's maximum token lifetime as the API shows it, in days: nil for none.
func lifetimeDaysOf(iv pgtype.Interval) *int {
	if !iv.Valid {
		return nil
	}
	days := int(iv.Days)
	return &days
}
