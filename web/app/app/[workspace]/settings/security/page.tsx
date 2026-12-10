import { GlobeIcon, KeyRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { api, type Domain, toSignIn, workspaceBySlug } from "@/lib/api";
import { isVerified } from "@/lib/domains";
import { signedOut } from "@/lib/result";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { needsSection, SsoHeader } from "./sso-header";

export const metadata: Metadata = { title: "Authentication security" };

// How members sign in to the workspace: for now single sign-on, before it's built: what it needs, and where the
// workspace stands. A verified domain is the first thing (owners and admins see whether there's one, from
// GET /workspaces/{id}/domains); the identity provider's details come with single sign-on itself
// (docs/engineering/single-sign-on.md). For its members only (MembersOnly, inside the page, so its loading.tsx stands
// in while that's asked).
export default function AuthenticationSecurityPage({ params }: PageProps<"/[workspace]/settings/security">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <AuthenticationSecurity slug={slug} />
    </MembersOnly>
  );
}

async function AuthenticationSecurity({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  let verified: number | undefined;
  if (can(role, "seeDomains")) {
    const res = await api<Domain[]>("GET", `/workspaces/${id}/domains?limit=100`);
    if (signedOut(res)) {
      return toSignIn();
    }
    verified = res.ok ? res.data.filter(isVerified).length : undefined;
  }
  return (
    <>
      <SsoHeader />
      <SettingsSection {...needsSection}>
        <SettingsList label="What single sign-on needs">
          <ListRow
            icon={<GlobeIcon />}
            title={
              <>
                <span id="sso-needs-domain">A verified domain</span>
                {verified !== undefined &&
                  (verified > 0 ? (
                    <Badge>{verified === 1 ? "1 verified" : `${verified} verified`}</Badge>
                  ) : (
                    <Badge variant="outline" className="text-muted-foreground">
                      None yet
                    </Badge>
                  ))}
              </>
            }
            description="Single sign-on is for the addresses at your workspace's verified domains, and only those."
            actions={
              <Link
                href={`/${slug}/settings/domains`}
                id="sso-needs-domain-link"
                aria-labelledby="sso-needs-domain-link sso-needs-domain"
                className={buttonVariants({ variant: "outline", size: "sm" })}
              >
                Verified domains
              </Link>
            }
          />
          <ListRow
            icon={<KeyRoundIcon />}
            title={
              <>
                <span>Your identity provider</span>
                <Badge variant="outline" className="text-muted-foreground">
                  Soon
                </Badge>
              </>
            }
            description="Its issuer URL, and the client ID and secret it gives Harbinger: entered here, and tested before it's required."
          />
        </SettingsList>
      </SettingsSection>
    </>
  );
}
