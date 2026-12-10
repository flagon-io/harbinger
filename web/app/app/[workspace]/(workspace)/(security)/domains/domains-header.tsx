import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The domains page's title and what it's for, written once for the page and its loading state.
export function DomainsHeader({ name }: { name?: string }) {
  return (
    <SettingsHeader title="Verified domains">
      <p>
        Prove {name ?? "this workspace"} owns a domain by publishing a DNS record at it. Invitations to addresses at a
        verified domain aren&apos;t limited to 5 a day, and single sign-on will be required of it. A domain is verified
        by one workspace at a time.
      </p>
    </SettingsHeader>
  );
}

/** The list's section: its heading and line, the same while it loads. */
export const domainsSection = {
  id: "domains",
  title: "Domains",
  description: "Each domain is checked by its TXT record: keep the record published once it's verified.",
} as const;
