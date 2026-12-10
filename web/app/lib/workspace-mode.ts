// Single-workspace mode (WORKSPACE_MODE=single, @harbinger/config's workspaceMode): the install runs one workspace,
// which its first person makes, and the API makes no other. So the app offers nothing about more than one: no
// workspace switcher, no way to make another, no Settings › Workspaces. Its addresses stay as they are (/<slug>/...).
// Kept free of Next.js and React so node --test runs it as it is.

import { workspaceMode } from "@harbinger/config";

type Env = Record<string, string | undefined>;

/** Whether the install runs a single workspace, read as each request is served: one image runs in every install. */
export function singleWorkspace(env: Env = process.env): boolean {
  return workspaceMode(env) === "single";
}

/** Your workspaces' page, about every workspace you're in: there's no such page where the install runs one. */
export const WORKSPACES_PAGE = "/settings/workspaces";

/** Making a workspace: where the install runs one, only its first person does, from where / sends them. */
export const NEW_WORKSPACE = "/new";

/**
 * links, less those about more than one workspace (your workspaces, making another) where the install runs a single
 * workspace: all of them otherwise.
 */
export function forWorkspaceMode<T extends { href?: string }>(links: readonly T[], single: boolean): T[] {
  return single ? links.filter((l) => l.href !== WORKSPACES_PAGE && l.href !== NEW_WORKSPACE) : [...links];
}
