package access

import "regexp"

// The field level (docs/engineering/permissions.md#the-field-level): a field its definition marks restricted has two
// permissions of its own, "<object>.<field>:read" and ":edit" (crm.deal.cost_price:read). A workspace makes fields as
// it goes, so they aren't declared at start, as an object's actions are: a field's permission is known by its shape,
// an object's key, a field's key and read or edit, and a role or a team grants it by name, at all, as it grants any
// permission. The built-in roles hold them by their level (FieldLevel): an owner every restricted field, an admin every
// one whose definition doesn't keep it for owners, a member none. internal/fields asks, for every record it shows, every
// write it takes and every filter it reads (fields.Project).

// FieldLevel is what an access holds of restricted fields beyond the ones it's granted by name.
type FieldLevel int

// The levels, narrowest first.
const (
	// NoFields holds only the restricted fields granted by name: a member's, and a workspace's own role's.
	NoFields FieldLevel = iota
	// AdminFields holds every restricted field but those kept for owners: an admin's.
	AdminFields
	// AllFields holds every restricted field: an owner's.
	AllFields
)

// fieldPermission is a restricted field's permission: an object's key (a namespace and a name), a field's key, and
// read or edit, as internal/fields names them.
var fieldPermission = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}:(read|edit)$`)

// FieldPermission is the permission reading (Read) or changing (Edit) the restricted field of object with this key:
// "crm.deal.cost_price:read".
func FieldPermission(object, field string, action Action) string {
	return object + "." + field + ":" + string(action)
}

// IsFieldPermission reports whether name is a restricted field's permission (FieldPermission): one no service
// declares, granted by name.
func IsFieldPermission(name string) bool { return fieldPermission.MatchString(name) }

// fieldGrant reports whether a grant of name at r counts: a restricted field's permission is held at all or not at
// all, as a permission with no object is.
func fieldGrant(name string, r Reach) bool { return IsFieldPermission(name) && r == All }

// Field reports whether a may read (Read) or change (Edit) the restricted field of object with this key: granted it
// by name, or holding it by its level, an admin's unless ownersOnly, the field's definition keeping it for owners. Any
// other action is refused.
func (a Access) Field(object, field string, action Action, ownersOnly bool) bool {
	if action != Read && action != Edit {
		return false
	}
	if a.Grants[FieldPermission(object, field, action)] == All {
		return true
	}
	switch a.Fields {
	case AllFields:
		return true
	case AdminFields:
		return !ownersOnly
	case NoFields:
	}
	return false
}

// fieldsHeld is the level both of two accesses hold: the narrower.
func fieldsHeld(a, b FieldLevel) FieldLevel { return min(a, b) }

// holdsField reports whether a holds the restricted field's permission name without knowing its definition: granted
// by name, or every restricted field (an owner). An admin's level doesn't count, since the field may be kept for
// owners: what can't be known is not held.
func (a Access) holdsField(name string) bool {
	return a.Grants[name] == All || a.Fields == AllFields
}

// fieldsLevelName is what Beyond names when an access holds restricted fields by a level wider than another's.
const fieldsLevelName = "restricted fields"
