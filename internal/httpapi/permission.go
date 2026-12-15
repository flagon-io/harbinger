package httpapi

import (
	"maps"

	"github.com/danielgtaylor/huma/v2"
)

// PermissionExtension names, in the OpenAPI document as on the operation, the permission an operation needs
// (internal/access), or AnyMemberPermission for one every member may call.
const PermissionExtension = "x-permission"

// AnyMemberPermission is the PermissionExtension of an operation any member of the workspace may call: what's theirs,
// or what the workspace shows everyone in it.
const AnyMemberPermission = "any-member"

// Permission is the Extensions of an operation that needs the permission named (docs/engineering/permissions.md),
// merged with others (App's, Tool's). Every operation under a workspace names one or says AnyMember, and the API
// won't start otherwise, nor with a permission nobody declared, nor one whose scope the operation's tokens don't
// need: the permission and the scope can't disagree.
func Permission(name string, with ...map[string]any) map[string]any {
	if name == "" || name == AnyMemberPermission {
		panic("httpapi: Permission needs a permission's name: AnyMember is for every member")
	}
	return merged(name, with)
}

// AnyMember is the Extensions of an operation under a workspace that every member may call, merged with others.
func AnyMember(with ...map[string]any) map[string]any { return merged(AnyMemberPermission, with) }

func merged(permission string, with []map[string]any) map[string]any {
	out := map[string]any{PermissionExtension: permission}
	for _, w := range with {
		maps.Copy(out, w)
	}
	return out
}

// PermissionOf is the permission op needs (Permission), AnyMemberPermission, or "" when it says neither.
func PermissionOf(op *huma.Operation) string {
	name, _ := op.Extensions[PermissionExtension].(string)
	return name
}
