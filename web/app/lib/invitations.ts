// An invitation's page's own checks. Kept free of Next.js so node --test runs it as it is.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

/** Whether id is an invitation's ID as the API writes them (invite_…), and nothing that could be a path. */
export function isInvitationId(id: string): boolean {
  return isTypeId(idPrefixes.invitation, id);
}
