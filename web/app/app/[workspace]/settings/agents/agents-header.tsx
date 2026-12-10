import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Agents and MCP page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function AgentsHeader() {
  return (
    <SettingsHeader title="Agents and MCP">
      <p>
        AI agents and assistants work in the workspace through Harbinger&apos;s MCP server, as the member who connects
        them: never with more than that member&apos;s role allows, and only in the workspaces they choose.
      </p>
    </SettingsHeader>
  );
}

/** The section with the MCP server's address, and how a client connects to it. */
export const serverSection = {
  id: "mcp-server",
  title: "MCP server",
  description: "Any member can connect an MCP client to it. There's no key to make or paste: the client signs them in.",
} as const;

/** The section with the agents members have connected to the workspace. */
export const agentsSection = {
  id: "agents",
  title: "Connected agents",
  description:
    "The MCP clients members have connected to this workspace, each acting as them. Removing one takes this workspace from it, and tells the member.",
} as const;

/** How a client connects, a step each: the same on the page and while it loads. */
export const connectSteps = [
  "Add a server of the HTTP (Streamable HTTP) kind at this address. There's no key or header to set.",
  "Ask the client to sign in, or call any tool. It opens Harbinger in your browser, by OAuth, with a code challenge (PKCE): sign in if you aren't already.",
  "Review what it asks for: its name and where it's from, its scopes, and which of your workspaces it may reach. Nothing is ticked for you.",
  "Approve, and the client calls Harbinger's tools as you, renewing its access each hour until it's revoked or removed.",
] as const;
