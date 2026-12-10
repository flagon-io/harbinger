// Where notifications reach someone, and which (GET /users/me/notification-settings), as settings shows them. Kept
// free of Next.js so node --test runs it as it is.

/** A workspace whose notifications go to another of the person's addresses than their default. */
export type NotificationRoute = { workspace_id: string; email_id: string; email: string };

/**
 * A kind of notification: whether it reaches the person by each channel (email, for now), or always does
 * (required), and why.
 */
export type NotificationCategory = {
  id: string;
  name: string;
  description: string;
  required: boolean;
  required_reason: string | null;
  channels: { email: boolean };
};

export type NotificationSettings = {
  /** the default address they chose, or null: their primary, whichever it is */
  email_id: string | null;
  /** where notifications reach them unless a workspace's route says otherwise */
  email: string;
  workspaces: NotificationRoute[];
  categories: NotificationCategory[];
};

/** An address notifications may go to: a verified one of the person's. */
export type AddressChoice = { id: string; email: string; is_primary: boolean };

/** The verified addresses notifications may go to, the primary first, as the API lists them. */
export function addressChoices(
  emails: readonly { id: string; email: string; is_primary: boolean; verified_at: string | null }[],
): AddressChoice[] {
  return emails
    .filter((e) => e.verified_at !== null)
    .map(({ id, email, is_primary }) => ({ id, email, is_primary }))
    .sort((a, b) => Number(b.is_primary) - Number(a.is_primary));
}

/** Each workspace, with the address its notifications go to when it has a route of its own; otherwise undefined. */
export function routedWorkspaces<W extends { id: string }>(
  workspaces: readonly W[],
  routes: readonly NotificationRoute[],
): (W & { route?: NotificationRoute })[] {
  const byWorkspace = new Map(routes.map((r) => [r.workspace_id, r]));
  return workspaces.map((w) => {
    const route = byWorkspace.get(w.id);
    return route ? { ...w, route } : { ...w };
  });
}

/** What a required category's switch says, where it can't be turned off. */
export function channelState(category: NotificationCategory): "always" | "on" | "off" {
  if (category.required) {
    return "always";
  }
  return category.channels.email ? "on" : "off";
}
