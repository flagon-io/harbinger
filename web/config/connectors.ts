// The connectors' registry, as the web apps name it: every connector Harbinger has or plans, what each is for and
// whether it's built. connectors.json is go generate's copy of services/connectors' registry, the one place it's
// written; the roadmap's apps name the ones a workspace can use meanwhile by slug. Whether one can be connected on a
// given server is that server's to say (GET /workspaces/{id}/connectors). Change it there, never here.

import data from "./connectors.json" with { type: "json" };

/** Whose a connection is: a member's own (connected accounts), or the workspace's (integrations). */
export type ConnectorOwner = "member" | "workspace";

export type ListedConnector = {
  /** Unique and stable: its connector's slug in the API. */
  slug: string;
  /** Its name, naming the system it connects to. */
  name: string;
  /** What a business keeps the system for. */
  category: string;
  /** Whose its connections may be. */
  owners: ConnectorOwner[];
  /** Planned and not built yet: listed as coming, never connectable. */
  planned: boolean;
  /** What it does, in a sentence. */
  description: string;
};

/** Every connector, in the registry's order. */
export const connectors: readonly ListedConnector[] = data.connectors as ListedConnector[];

/** The connector with this slug, if the registry has it. */
export function connectorNamed(slug: string): ListedConnector | undefined {
  return connectors.find((c) => c.slug === slug);
}
