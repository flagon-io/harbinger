import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api, type Member, type Result } from "@/lib/api";
import { noSuch } from "@/lib/result";
import { type RoutePlan, routePlansPath, type Territory, territoriesPath } from "@/lib/routing";

// What the Field service app's route pages ask the API for, each once a request: the workspace's territories and
// members (who work them), and a territory or a plan the address names.

/** The workspace's territories, the first 100, by name. */
export const territoriesOf = cache((workspaceId: string) =>
  api<Territory[]>("GET", `${territoriesPath(workspaceId)}?limit=100`),
);

/** The workspace's first 100 members: who can work a territory, and whose names the pages show. */
export const membersOf = cache((workspaceId: string) =>
  api<Member[]>("GET", `/workspaces/${encodeURIComponent(workspaceId)}/members?limit=100`),
);

/**
 * The territory an address names. An ID that isn't a territory's is a 404 without asking, as one that doesn't exist,
 * where the API would refuse it with 422.
 */
export const territoryAt = cache((workspaceId: string, territoryId: string): Promise<Result<Territory>> =>
  isTypeId(idPrefixes.territory, territoryId)
    ? api<Territory>("GET", territoriesPath(workspaceId, territoryId))
    : Promise.resolve(noSuch<Territory>()),
);

/** The route plan an address names, as territoryAt. */
export const routePlanAt = cache((workspaceId: string, planId: string): Promise<Result<RoutePlan>> =>
  isTypeId(idPrefixes.routePlan, planId)
    ? api<RoutePlan>("GET", routePlansPath(workspaceId, planId))
    : Promise.resolve(noSuch<RoutePlan>()),
);
