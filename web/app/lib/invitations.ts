// An invitation's page's own checks. Kept free of Next.js so node --test runs it as it is.

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Whether id is an invitation's ID as the API writes them: a UUID, and nothing that could be a path. */
export function isInvitationId(id: string): boolean {
  return UUID.test(id);
}
