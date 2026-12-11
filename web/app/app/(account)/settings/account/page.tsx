import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { api, currentUser, toSignIn } from "@/lib/api";
import { byOutcome, type DeletionCheck, type DeletionWorkspace, outcomeDescription } from "@/lib/account-deletion";
import { signedOut } from "@/lib/result";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "../_settings/load-error";
import { AccountHeader, deleteSection, exportSection } from "./account-sections";
import { DeleteAccount } from "./delete-account";
import { ExportAccount } from "./export-account";

export const metadata: Metadata = { title: "Account" };

// Your account as a whole: what it is (when you made it, its ID for support), a copy of everything kept about you,
// and deleting it. What deleting does to each of your workspaces is asked first (GET /users/me/deletion-checks): a
// workspace whose only owner you are, with others in it, stops it, and is listed with the way to its settings, to
// hand it over or delete it.
export default async function AccountPage() {
  const [user, check] = await Promise.all([currentUser(), api<DeletionCheck>("GET", "/users/me/deletion-checks")]);
  if (!user || signedOut(check)) {
    return toSignIn();
  }
  return (
    <>
      <AccountHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection id="about" title="About your account">
          <FactList
            facts={[
              ["Made", <LocalTime key="made" value={user.created_at} />],
              [
                "Account ID",
                <code key="id" className="font-mono text-xs break-all">
                  {user.id}
                </code>,
              ],
            ]}
          />
        </SettingsSection>
        <SettingsSection {...exportSection} action={<ExportAccount />}>
          {null}
        </SettingsSection>
        {check.ok ? (
          <Deletion check={check.data} email={user.email} />
        ) : (
          <SettingsSection {...deleteSection} destructive>
            <LoadError
              title="What deleting your account would do can't be loaded just now"
              requestId={check.requestId}
            />
          </SettingsSection>
        )}
      </div>
    </>
  );
}

function Deletion({ check, email }: { check: DeletionCheck; email: string }) {
  const groups = byOutcome(check.workspaces);
  return (
    <SettingsSection
      {...deleteSection}
      destructive
      description={
        check.ready
          ? "Everything here goes, and can't be brought back. The security log keeps a record that it was deleted."
          : groups.blocks.length > 0
            ? "First, each workspace below needs another owner, or deleting: you're its only owner, and others are in it."
            : "First, each workspace below needs its legal hold released: a hold keeps it."
      }
      action={<DeleteAccount email={email} deletes={groups.deleted.length} disabled={!check.ready} />}
    >
      {check.workspaces.length > 0 && (
        <SettingsList label="Your workspaces, and what deleting your account does to each">
          {[...groups.blocks, ...groups.held, ...groups.deleted, ...groups.left].map((w) => (
            <WorkspaceRow key={w.id} workspace={w} />
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}

function WorkspaceRow({ workspace }: { workspace: DeletionWorkspace }) {
  return (
    <ListRow
      icon={<WorkspaceMark name={workspace.name} small />}
      title={<span className="min-w-0 wrap-break-word">{workspace.name}</span>}
      description={outcomeDescription(workspace)}
      actions={
        workspace.outcome === "blocks" && (
          <Link
            href={`/${workspace.slug}/settings#danger`}
            className={buttonVariants({ variant: "outline", size: "sm" })}
            aria-label={`Open settings for ${workspace.name}`}
          >
            Open settings
          </Link>
        )
      }
    />
  );
}
