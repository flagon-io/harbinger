import { BoxIcon, BoxesIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type ObjectDef, fieldCount, isCustom, liveFields, managesObjects } from "@/lib/objects";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { NewObjectDialog } from "./new-object-dialog";
import { objectsSection } from "./object-sections";

export const metadata: Metadata = { title: "Objects" };

// The workspace's objects (GET /workspaces/{id}/objects), by key, a page at a time, for every member to see: its
// apps' and its own, each with what it's for and how many fields it has, linking to its page. Owners and admins make
// new ones. The layout has already turned away anyone who isn't in the workspace.
export default async function ObjectsPage({ params, searchParams }: PageProps<"/[workspace]/objects">) {
  const [{ workspace: slug }, { cursor }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const query = new URLSearchParams({ limit: "100", ...(page ? { cursor: page } : {}) });
  const res = await api<ObjectDef[]>("GET", `/workspaces/${id}/objects?${query}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const creates = managesObjects(role);
  const shown = res.ok ? res.data.filter((o) => !o.archived) : [];
  return (
    <>
      <SettingsHeader title="Objects">
        <p>
          The kinds of records {name} keeps, and the fields each one holds.{" "}
          {creates ? "Owners and admins make new ones." : "Owners and admins make them: ask one of them for a new one."}
        </p>
      </SettingsHeader>
      {res.ok ? (
        <SettingsSection {...objectsSection} action={creates && <NewObjectDialog slug={slug} workspaceId={id} />}>
          {shown.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No objects yet</EmptyTitle>
                <EmptyDescription>
                  {creates
                    ? "Make one for something the workspace keeps track of, then add its fields and its records."
                    : "When the owners or admins make one, it's listed here."}
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <SettingsList label="Objects">
              {shown.map((object) => (
                <ListRow
                  key={object.key}
                  icon={isCustom(object) ? <BoxIcon /> : <BoxesIcon />}
                  title={
                    <>
                      <Link
                        href={`/${slug}/objects/${encodeURIComponent(object.key)}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {object.plural_label}
                      </Link>
                      <Badge variant="outline">{isCustom(object) ? "Custom" : `From ${object.owner}`}</Badge>
                    </>
                  }
                  description={
                    <>
                      <code className="font-mono text-xs">{object.key}</code> · {fieldCount(liveFields(object).length)}
                      {object.description && <> · {object.description}</>}
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/objects`} cursor={page} next={cursorOf(res.next)} first="First" more="More" />
        </SettingsSection>
      ) : (
        <LoadError title="The objects can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
