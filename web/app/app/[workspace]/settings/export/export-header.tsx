import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The Import and export page's words, known before the API answers: written once, for the page and its loading.tsx.
export function ImportExportHeader() {
  return (
    <SettingsHeader title="Import and export">
      <p>
        Take everything the workspace holds out as one archive, or bring in an archive exported from Harbinger: from
        this workspace or another, on this installation or another.
      </p>
    </SettingsHeader>
  );
}

export const exportSection = {
  id: "export",
  title: "Export",
  description:
    "Everything the workspace holds, in one archive: each kind of record as JSON Lines and as CSV, with a manifest describing them. Free on every plan; you're emailed when it's ready.",
} as const;

export const importSection = {
  id: "import",
  title: "Import",
  description:
    "Bring in an archive exported from Harbinger. It's checked first, as a dry run, so you see every change before anything is written; nothing is, until you import it. The workspace it came from is never changed.",
} as const;

export const recentImportsSection = {
  id: "recent-imports",
  title: "Recent imports",
  description: "Each import, newest first: open one to see what it found and what it changed.",
} as const;
