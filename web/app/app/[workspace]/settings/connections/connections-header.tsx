import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The connections page's title and what it's for, written once for the page and its loading state.
export function ConnectionsHeader({ name }: { name?: string }) {
  return (
    <SettingsHeader title="Connections">
      <p>
        Connect {name ?? "this workspace"} to the other systems it uses, such as the contacts to import. Each can be
        tested, step by step, and keeps its recent activity. Each member connects their own calendar in their settings.
      </p>
    </SettingsHeader>
  );
}

/** The list's section: its heading and line, the same while it loads. */
export const connectionsSection = {
  id: "connections",
  title: "Connections",
  description: "What's connected, how it stands, and what can be connected.",
} as const;
