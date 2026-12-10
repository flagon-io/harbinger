import { BadgeCheckIcon, ShieldQuestionIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { AuthFrame } from "@/app/(auth)/_auth/auth-frame";
import { api, currentUser, myWorkspaces, toSignIn } from "@/lib/api";
import { installChoices, type InstallableApp } from "@/lib/apps";
import { signedOut } from "@/lib/result";

import { inAccountShell } from "../../../_account/in-account-shell";
import { InstallChooser } from "./install-chooser";

export const metadata: Metadata = { title: "Install an app", robots: { index: false } };

// Installing an app, from the link its owner shares (/apps/<slug>/install): who it says it is, the workspace that owns
// it, and whether we've verified that, what it asks of a workspace and why, in its words, beside what each scope allows, in ours, and where
// its events would go. Then the workspace to install it on: any of yours for a public app, only the workspace that owns
// it for a private one. One you own or administer installs it at once, accepting the version shown; on any other you
// ask its owners and admins. An app you can't see (another workspace's private one) is the same as none. Signed out,
// it's sign in first, coming back here.
export default async function InstallPage({ params }: PageProps<"/apps/[appSlug]/install">) {
  const { appSlug } = await params;
  const here = `/apps/${encodeURIComponent(appSlug)}/install`;
  const [user, inShell] = await Promise.all([currentUser(), inAccountShell()]);
  if (!user) {
    return toSignIn(here);
  }
  const res = await api<InstallableApp[]>("GET", `/installable-apps?slug=${encodeURIComponent(appSlug)}`);
  if (signedOut(res)) {
    return toSignIn(here);
  }
  const app = res.ok ? res.data.find((a) => a.slug === appSlug) : undefined;
  if (!app) {
    return (
      <AuthFrame
        inShell={inShell}
        title={res.ok ? "This app isn't here" : "This app can't be shown just now"}
        subtitle={
          res.ok
            ? "There's no app at this link that you can install: it may have been deleted, or be only for the workspace that owns it."
            : "Harbinger didn't answer as it should. Try again in a moment."
        }
      >
        <Link href="/" prefetch={false} className={buttonVariants({ variant: "outline" })}>
          Back to your workspaces
        </Link>
      </AuthFrame>
    );
  }
  // A private app is only for the workspace that owns it; a public one, for any of yours.
  const workspaces = installChoices(app, await myWorkspaces());
  return (
    <AuthFrame
      inShell={inShell}
      width="wide"
      title={`Install ${app.name}`}
      subtitle={app.description || "Its owner hasn't said what it does."}
    >
      <div className="flex flex-col gap-6">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          {app.verified ? (
            <Badge variant="secondary">
              <BadgeCheckIcon aria-hidden data-icon="inline-start" />
              Verified
            </Badge>
          ) : (
            <Badge variant="outline">
              <ShieldQuestionIcon aria-hidden data-icon="inline-start" />
              Unverified
            </Badge>
          )}
          {app.workspace_name && <span className="text-muted-foreground">By {app.workspace_name}</span>}
          <span className="text-muted-foreground">Version {app.version.version}</span>
          {app.homepage_url && <NewTabLink href={app.homepage_url}>{hostOf(app.homepage_url)}</NewTabLink>}
        </div>
        {!app.verified && (
          <p className="text-sm text-muted-foreground">
            We haven&apos;t verified who&apos;s behind it: its name and words are its owner&apos;s. Install it only if
            you trust them.
          </p>
        )}
        <section aria-labelledby="install-scopes" className="flex flex-col gap-2">
          <h2 id="install-scopes" className="text-sm font-medium">
            What it may do in the workspace
          </h2>
          {app.scopes.length > 0 ? (
            <ul className="flex flex-col divide-y rounded-lg border text-sm">
              {app.scopes.map((s) => (
                <li key={s.name} className="flex flex-col gap-1 px-3 py-2">
                  <code className="font-mono font-medium">{s.name}</code>
                  <span className="text-muted-foreground">{s.description}</span>
                  <span>
                    <span className="text-muted-foreground">Why: </span>
                    {s.reason}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">
              It asks nothing of a workspace, so it can&apos;t be installed.
            </p>
          )}
        </section>
        {app.tools.length > 0 && (
          <section aria-labelledby="install-tools" className="flex flex-col gap-2">
            <h2 id="install-tools" className="text-sm font-medium">
              Tools it adds for agents
            </h2>
            <p className="text-sm text-muted-foreground">
              Members&apos; agents may call these in the workspace, as their tokens allow. Each call sends what
              it&apos;s given to the app&apos;s servers, and is written to the security log.
            </p>
            <ul className="flex flex-col divide-y rounded-lg border text-sm">
              {app.tools.map((t) => (
                <li key={t.name} className="flex flex-col gap-1 px-3 py-2">
                  <code className="font-mono font-medium">{t.name}</code>
                  <span>{t.description}</span>
                  <span className="text-muted-foreground">
                    Sent to <span className="font-mono break-all">{hostOf(t.url)}</span>
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}
        {(app.webhook_url || app.events.length > 0) && (
          <section aria-labelledby="install-events" className="flex flex-col gap-1 text-sm">
            <h2 id="install-events" className="font-medium">
              What it&apos;s told
            </h2>
            {app.events.length > 0 && (
              <p className="text-muted-foreground">
                Events: <span className="font-mono">{app.events.join(", ")}</span>
              </p>
            )}
            {app.webhook_url && (
              <p className="text-muted-foreground">
                Sent to <span className="font-mono break-all">{hostOf(app.webhook_url)}</span>
              </p>
            )}
          </section>
        )}
        {app.scopes.length === 0 ? null : workspaces.length === 0 && app.visibility === "private" ? (
          <p className="text-sm text-muted-foreground">
            It&apos;s only for the workspace that owns it, and you&apos;re not in that one.
          </p>
        ) : workspaces.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            You&apos;re in no workspace yet.{" "}
            <Link href="/new" className="text-foreground underline underline-offset-4">
              Create one
            </Link>{" "}
            to install it on.
          </p>
        ) : (
          <InstallChooser
            app={{ id: app.id, name: app.name, versionId: app.version.id }}
            workspaces={workspaces.map(({ id, slug, name, role }) => ({ id, slug, name, role }))}
          />
        )}
      </div>
    </AuthFrame>
  );
}

// A URL's host, to say where something is without its path: the URL itself when it isn't one.
function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}
