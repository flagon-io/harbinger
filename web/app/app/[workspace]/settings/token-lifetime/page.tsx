import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { workspaceBySlug } from "@/lib/api";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { TokenLifetimeForm } from "./token-lifetime-form";
import { lifetimeSection, TokenLifetimeHeader } from "./token-lifetime-header";

export const metadata: Metadata = { title: "Token lifetime" };

// The workspace's maximum token lifetime (max_token_lifetime_days, on the workspace itself): its owners set it, and
// every other member sees what it is, since it decides whether their own tokens reach the workspace.
export default function TokenLifetimePage({ params }: PageProps<"/[workspace]/settings/token-lifetime">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <TokenLifetime slug={slug} />
    </MembersOnly>
  );
}

async function TokenLifetime({ slug }: { slug: Promise<string> }) {
  const workspace = await workspaceBySlug(await slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role, max_token_lifetime_days: current } = workspace.data;
  return (
    <>
      <TokenLifetimeHeader />
      <SettingsSection {...lifetimeSection}>
        <TokenLifetimeForm workspaceId={id} current={current} manage={can(role, "administer")} />
        {!can(role, "administer") && (
          <p className="text-sm text-muted-foreground">Only owners change it: they&apos;re listed under Members.</p>
        )}
      </SettingsSection>
    </>
  );
}
