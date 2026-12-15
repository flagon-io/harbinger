import { ListIcon } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { ScrollingTable } from "@/app/[workspace]/settings/billing/scrolling-table";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  type FieldType,
  type ObjectDef,
  type ObjectRecord,
  displayValue,
  formFields,
  isCustom,
  isObjectKey,
  liveFields,
  managesObjects,
  offeredTypes,
  recordColumns,
  recordName,
  typeLabel,
} from "@/lib/objects";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { listData } from "../../_views/data";
import { fieldsSection, recordsSection } from "../object-sections";
import { AddFieldDialog } from "./add-field-dialog";
import { CustomObjectList } from "./custom-object-list";
import { NewRecordDialog } from "./new-record-dialog";
import { ArchiveField, DeleteRecord } from "./row-actions";

// The object at /<slug>/objects/<key> (GET /workspaces/{id}/objects/{key}): once for the title and once for the page,
// asked once. A key that can't be one is no such object, without asking.
const objectByKey = cache(async (slug: string, key: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok || !isObjectKey(key)) {
    return { workspace, res: undefined };
  }
  const res = await api<ObjectDef>("GET", `/workspaces/${workspace.data.id}/objects/${encodeURIComponent(key)}`);
  return { workspace, res };
});

// Titled by the object's plural name, for the workspace's members.
export async function generateMetadata({ params }: PageProps<"/[workspace]/objects/[object]">): Promise<Metadata> {
  const { workspace, object } = await params;
  const { res } = await objectByKey(workspace, object);
  return { title: res?.ok ? res.data.plural_label : "Object" };
}

// One of the workspace's objects: its records, when it's one of the workspace's own (custom.*), in a table of its
// fields, with a form to make one that any member may use; then its fields, which owners and admins add to and
// archive. An app's object lists its fields here; its records are the app's to show. The layout has already turned
// away anyone who isn't in the workspace.
export default async function ObjectPage({ params, searchParams }: PageProps<"/[workspace]/objects/[object]">) {
  const [{ workspace: slug, object: param }, { cursor, view }] = await Promise.all([params, searchParams]);
  // A key has no character an address escapes: one with an escape is no such object (isObjectKey).
  const key = param;
  const { workspace, res } = await objectByKey(slug, key);
  if (!workspace.ok) {
    return null;
  }
  if (!res || (!res.ok && res.status === 404)) {
    notFound();
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Object" />
        <LoadError title="This object can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const object = res.data;
  const { id: workspaceId, role } = workspace.data;
  const manages = managesObjects(role);
  const custom = isCustom(object);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const query = new URLSearchParams({ limit: "25", ...(page ? { cursor: page } : {}) });
  // A list that takes the filter language is drawn with its views and filters; one that doesn't yet, a page at a time.
  const [catalog, list] = await Promise.all([
    api<FieldType[]>("GET", "/field-types?limit=100"),
    custom ? listData(workspaceId, role, key, typeof view === "string" ? view : undefined) : undefined,
  ]);
  const records =
    custom && !list?.filterable
      ? await api<ObjectRecord[]>(
          "GET",
          `/workspaces/${workspaceId}/objects/${encodeURIComponent(key)}/records?${query}`,
        )
      : undefined;
  if (records && signedOut(records)) {
    return toSignIn();
  }
  const types = catalog.ok ? catalog.data : [];
  const fields = liveFields(object);
  const columns = recordColumns(object);
  const base = `/${slug}/objects/${encodeURIComponent(object.key)}`;
  return (
    <>
      <PageHeader title={object.plural_label}>
        {object.description && <p className="wrap-break-word whitespace-pre-line">{object.description}</p>}
        <p>
          <code className="font-mono text-sm">{object.key}</code>
          {custom ? " · The workspace's own." : ` · From the ${object.owner} app, whose records it shows.`}
        </p>
      </PageHeader>
      <div className="flex flex-col gap-10">
        {list?.filterable && (
          <SettingsSection
            {...recordsSection}
            description={`The workspace's ${object.plural_label.toLowerCase()}: filter, sort and lay them out, and save it as a view to come back to. Any member adds them.`}
            action={
              <NewRecordDialog
                workspaceId={workspaceId}
                objectKey={object.key}
                label={object.label}
                fields={formFields(object)}
              />
            }
          >
            <CustomObjectList
              workspaceId={workspaceId}
              object={object}
              catalog={types}
              views={list.views}
              initialView={list.initialView}
              first={list.first}
              viewer={list.viewer}
              members={list.members}
              teams={list.teams}
              myTeams={list.myTeams}
            />
          </SettingsSection>
        )}
        {records &&
          (records.ok ? (
            <SettingsSection
              {...recordsSection}
              description={`Every ${object.label.toLowerCase()} in the workspace, newest first. Any member adds them.`}
              action={
                <NewRecordDialog
                  workspaceId={workspaceId}
                  objectKey={object.key}
                  label={object.label}
                  fields={formFields(object)}
                />
              }
            >
              {records.data.length === 0 && !page ? (
                <Empty className="border">
                  <EmptyHeader>
                    <EmptyTitle>No {object.plural_label.toLowerCase()} yet</EmptyTitle>
                    <EmptyDescription>Add the first one, and it&apos;s listed here.</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <ScrollingTable label={object.plural_label}>
                  <TableHeader>
                    <TableRow>
                      {object.numbering && <TableHead>Number</TableHead>}
                      {columns.map((f) => (
                        <TableHead key={f.key}>{f.label}</TableHead>
                      ))}
                      <TableHead>
                        <span className="sr-only">Actions</span>
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {records.data.map((record) => (
                      <TableRow key={record.id}>
                        {object.numbering && <TableCell className="font-mono">{record.number}</TableCell>}
                        {columns.map((f, i) => {
                          const value = displayValue(f, record.fields[f.key]);
                          return (
                            <TableCell
                              key={f.key}
                              className={
                                i === 0 ? "max-w-64 truncate font-medium" : "max-w-64 truncate text-muted-foreground"
                              }
                            >
                              {value === "" ? <span aria-label="Empty">-</span> : value}
                            </TableCell>
                          );
                        })}
                        <TableCell className="text-right">
                          <DeleteRecord
                            workspaceId={workspaceId}
                            objectKey={object.key}
                            record={{ id: record.id, name: recordName(object, record) }}
                          />
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </ScrollingTable>
              )}
              <Pager base={base} cursor={page} next={cursorOf(records.next)} first="Newest" more="Older" />
            </SettingsSection>
          ) : (
            <LoadError title="Its records can't be loaded just now" requestId={records.requestId} />
          ))}
        <SettingsSection
          {...fieldsSection}
          action={
            manages &&
            object.custom_fields &&
            catalog.ok && (
              <AddFieldDialog workspaceId={workspaceId} objectKey={object.key} types={offeredTypes(types)} />
            )
          }
        >
          <SettingsList label="Fields">
            {fields.map((f) => (
              <ListRow
                key={f.key}
                icon={<ListIcon />}
                title={
                  <>
                    <span className="min-w-0 wrap-break-word">{f.label}</span>
                    {f.key === object.display_field && <Badge variant="secondary">Names records</Badge>}
                    {f.required && <Badge variant="outline">Required</Badge>}
                    {f.built_in && <Badge variant="outline">Built in</Badge>}
                  </>
                }
                description={
                  <>
                    {typeLabel(types, f.type)} · <code className="font-mono text-xs">{f.key}</code>
                    {f.description && <> · {f.description}</>}
                  </>
                }
                actions={
                  manages &&
                  !f.built_in &&
                  f.owner === "workspace" && <ArchiveField workspaceId={workspaceId} objectKey={object.key} field={f} />
                }
              />
            ))}
          </SettingsList>
        </SettingsSection>
      </div>
    </>
  );
}
