// What deleting someone's account does to each of their workspaces (GET /users/me/deletion-checks), and their
// account's export's file name. Kept free of Next.js so node --test runs it as it is.

/**
 * What happens to a workspace when its member deletes their account: blocks, they're its only owner and it has
 * others in it, so the deletion waits until they hand it over or delete it; held, they're its only member and a legal
 * hold keeps it, so the deletion waits until the hold is released; deleted, they're its only member, and it goes with
 * them; left, they leave it.
 */
export type DeletionOutcome = "blocks" | "held" | "deleted" | "left";

export type DeletionWorkspace = {
  id: string;
  slug: string;
  name: string;
  role: "owner" | "admin" | "member";
  members: number;
  outcome: DeletionOutcome;
};

export type DeletionCheck = { ready: boolean; workspaces: DeletionWorkspace[] };

/** The workspaces with each outcome, in the API's order. */
export function byOutcome(workspaces: readonly DeletionWorkspace[]): Record<DeletionOutcome, DeletionWorkspace[]> {
  const groups: Record<DeletionOutcome, DeletionWorkspace[]> = { blocks: [], held: [], deleted: [], left: [] };
  for (const w of workspaces) {
    groups[w.outcome].push(w);
  }
  return groups;
}

/** A line on what happens to a workspace. */
export function outcomeDescription(w: DeletionWorkspace): string {
  const others = w.members - 1;
  const people = `${others} other ${others === 1 ? "member" : "members"}`;
  switch (w.outcome) {
    case "blocks":
      return `You're its only owner, with ${people}. Make one of them an owner, or delete the workspace, first.`;
    case "held":
      return "It has a legal hold in force, which keeps it. Release the hold first.";
    case "deleted":
      return "You're its only member: it's deleted with your account, and everything in it.";
    case "left":
      return `You leave it. It stays, for its ${people}.`;
  }
}

/** The name to save an export as, the API's own: dated in UTC. */
export function exportFileName(now: Date): string {
  return `harbinger-account-${now.toISOString().slice(0, 10)}.json`;
}

/** Whether what's typed confirms the address: as the API compares them, trimmed, whatever the case. */
export function confirmsAddress(typed: string, email: string): boolean {
  return typed.trim().toLowerCase() === email.trim().toLowerCase();
}
