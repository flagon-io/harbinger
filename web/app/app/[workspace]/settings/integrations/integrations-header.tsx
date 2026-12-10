import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The integrations page's title and what it's for, written once for the page and its loading state.
export function IntegrationsHeader({ name }: { name?: string }) {
  return (
    <SettingsHeader title="Integrations">
      <p>
        Connect {name ?? "this workspace"} to the other systems it uses, such as the contacts to import. Each can be
        tested, step by step, and keeps its recent activity. Each member links their own accounts, such as their
        calendar, in their settings, under Connected accounts.
      </p>
    </SettingsHeader>
  );
}

/** The list's section: its heading and line, the same while it loads. */
export const integrationsSection = {
  id: "integrations",
  title: "Integrations",
  description: "What the workspace has connected, how each stands, and what it can connect.",
} as const;
