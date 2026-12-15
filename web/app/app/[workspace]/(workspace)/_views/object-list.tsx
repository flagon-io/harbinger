"use client";

import { type ReactNode, useEffect, useRef, useState } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { type FilterState, fieldOf, filterableFields, sortableFields } from "@/lib/filters";
import type { FieldType, ObjectDef } from "@/lib/objects";
import {
  type ListParams,
  type ListState,
  type View,
  type Viewer,
  boardFields,
  changed,
  defaultState,
  definitionOf,
  paramsOf,
  queryOf,
  stateOf,
} from "@/lib/views";

import { nextListPage, queryList, runView } from "./actions";
import { FilterBuilder, FilterChips } from "./filter-builder";
import { ColumnsPicker, LayoutPicker, SortPicker } from "./list-controls";
import type { Directory, ListPage, ListRecord } from "./list-page";
import { RecordsBoard, RecordsTable } from "./records";
import { ViewsBar } from "./views-bar";

type Choice = { key: string; label: string };

/** How long the list waits after a change before asking, so typing a value asks once. */
const SETTLE_MS = 300;

// An object's list with its views bar, filter builder, sort, columns and layout: what the list shows is its state,
// run through the object's list as the person looking (QUERY by the POST override, or the open view's own records
// when it's unchanged), its pages followed as the API names them, a "Load more" button at a time. The open view is
// in the page's address (?view=), so a reload or a link comes back to it; what's changed and unsaved is the page's.
export function ObjectList({
  workspaceId,
  object,
  catalog,
  views: initialViews,
  initialView,
  first,
  viewer,
  members,
  teams,
  myTeams,
  rowActions,
  params = {},
  recordHref,
}: {
  workspaceId: string;
  object: ObjectDef;
  catalog: readonly FieldType[];
  views: readonly View[];
  initialView?: string;
  /** The first page, as the page asked for it: the open view's, or every record. */
  first: ListPage;
  viewer: Viewer;
  members: readonly Choice[];
  /** Every team, to name a team field's values. */
  teams: readonly Choice[];
  /** The teams the viewer is in, to share a view with one. */
  myTeams: readonly Choice[];
  rowActions?: (record: ListRecord) => ReactNode;
  /** The list's own parameters, beside its filter (a job's technician): they narrow whatever it shows, a view too. */
  params?: ListParams;
  /** Where a record's own page is, when it has one: its name links there. */
  recordHref?: (record: ListRecord) => string;
}) {
  const makeId = () => crypto.randomUUID();
  const [views, setViews] = useState<View[]>([...initialViews]);
  const [selected, setSelected] = useState<View | undefined>(() => initialViews.find((v) => v.id === initialView));
  const [state, setState] = useState<ListState>(() =>
    selected ? stateOf(selected.definition, object, makeId) : defaultState(object),
  );
  // Where the list's state started: the open view's, or the list's own; what's unsaved is what differs from it.
  const [start, setStart] = useState<ListState>(state);
  const [page, setPage] = useState<ListPage>(first);
  const [records, setRecords] = useState<ListRecord[]>(first.ok ? first.records : []);
  const [loading, setLoading] = useState(false);
  const [more, setMore] = useState(false);
  const asked = useRef(0);

  const typeOf = (key: string) => fieldOf(object, key)?.type;
  const filterable = filterableFields(object);
  const sortable = sortableFields(object, catalog);
  const columnFields = [...object.fields.filter((f) => !f.archived), ...filterable.filter((f) => f.owner === "system")];
  const directory: Directory = {
    members: Object.fromEntries(members.map((m) => [m.key, m.label])),
    teams: Object.fromEntries(teams.map((t) => [t.key, t.label])),
  };
  const query = JSON.stringify(queryOf(state, typeOf));
  const edited = changed(state, start, typeOf);
  const narrowing = paramsOf(params);
  // A view runs as itself unless it's changed, or the list's own parameters narrow it: then by the list's QUERY.
  const asView = selected !== undefined && !edited && narrowing === "";
  // Drawn again by the server (a record made or deleted beside the list): the list runs again as it stands.
  const [reload, setReload] = useState(0);
  const drawn = useRef(first);
  useEffect(() => {
    if (drawn.current !== first) {
      drawn.current = first;
      setReload((r) => r + 1);
    }
  }, [first]);
  const ran = useRef(`0|${selected?.id ?? ""}|${query}|${narrowing}`);

  // The list runs again whenever its query changes, a moment after the last change; an older answer arriving late
  // is dropped. The open view, unchanged, runs as the view.
  useEffect(() => {
    const at = `${reload}|${selected?.id ?? ""}|${query}|${narrowing}`;
    if (at === ran.current) {
      return;
    }
    const n = ++asked.current;
    const timer = setTimeout(async () => {
      setLoading(true);
      const res =
        selected && asView
          ? await runView(workspaceId, selected.id)
          : await queryList(workspaceId, object.key, JSON.parse(query), params);
      if (n !== asked.current) {
        return;
      }
      ran.current = at;
      setLoading(false);
      setPage(res);
      if (res.ok) {
        setRecords(res.records);
      }
    }, SETTLE_MS);
    return () => clearTimeout(timer);
    // params is read through narrowing, its text, so a new object with the same parameters asks nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reload, query, selected, asView, narrowing, workspaceId, object.key]);

  function open(view: View | undefined) {
    const next = view ? stateOf(view.definition, object, makeId) : defaultState(object);
    setSelected(view);
    setState(next);
    setStart(next);
    const url = new URL(window.location.href);
    if (view) {
      url.searchParams.set("view", view.id);
    } else {
      url.searchParams.delete("view");
    }
    window.history.replaceState(null, "", url);
  }

  async function loadMore() {
    if (!page.ok || !page.next) {
      return;
    }
    setMore(true);
    const res = await nextListPage(workspaceId, object.key, page.next, selected && asView ? selected.id : undefined);
    setMore(false);
    setPage(res.ok ? { ...res, total: res.total ?? page.total } : res);
    if (res.ok) {
      setRecords((r) => [...r, ...res.records]);
    }
  }

  const setFilter = (filter: FilterState) => setState((s) => ({ ...s, filter, raw: undefined }));
  const boardBy = state.layout.type === "board" ? object.fields.find((f) => f.key === state.layout.field) : undefined;
  const plural = object.plural_label.toLowerCase();

  return (
    <div className="flex flex-col gap-3">
      <ViewsBar
        workspaceId={workspaceId}
        object={object.key}
        views={views}
        selected={selected}
        viewer={viewer}
        teams={myTeams}
        edited={edited}
        definition={() => definitionOf(state, typeOf)}
        onSelect={open}
        onViews={(next, view) => {
          setViews(next);
          if (view) {
            // Saved: the view is what the list shows, so nothing's left unsaved and nothing needs running again.
            setSelected(view);
            setStart(state);
            ran.current = `${reload}|${view.id}|${query}|${narrowing}`;
            const url = new URL(window.location.href);
            url.searchParams.set("view", view.id);
            window.history.replaceState(null, "", url);
          } else {
            open(undefined);
          }
        }}
      />
      <div role="toolbar" aria-label={`${object.plural_label} list`} className="flex flex-wrap items-center gap-2">
        <FilterBuilder
          workspaceId={workspaceId}
          fields={filterable}
          catalog={catalog}
          state={state.filter}
          onChange={setFilter}
          members={members}
          teams={teams}
          locked={state.raw !== undefined}
        />
        <SortPicker fields={sortable} sort={state.sort} onChange={(sort) => setState((s) => ({ ...s, sort }))} />
        <ColumnsPicker
          fields={columnFields}
          columns={state.columns}
          onChange={(columns) => setState((s) => ({ ...s, columns }))}
        />
        <LayoutPicker
          layout={state.layout}
          boardFields={boardFields(object)}
          onChange={(layout) => setState((s) => ({ ...s, layout }))}
        />
        <p aria-live="polite" className="ml-auto flex items-center gap-2 text-sm text-muted-foreground">
          {loading ? (
            <>
              <Spinner aria-hidden />
              Loading {plural}…
            </>
          ) : page.ok && page.total !== undefined ? (
            `${page.total} ${page.total === "1" ? object.label.toLowerCase() : plural}`
          ) : null}
        </p>
      </div>
      <FilterChips state={state.filter} fields={filterable} names={directory} onChange={setFilter} />
      {!page.ok ? (
        <Alert variant="destructive">
          <AlertTitle>This list can&apos;t be shown</AlertTitle>
          <AlertDescription>
            <p>{page.message}</p>
            {page.errors && (
              <ul className="list-disc pl-5">
                {Object.entries(page.errors).map(([at, message]) => (
                  <li key={at}>
                    <code className="font-mono text-xs">{at}</code>: {message}
                  </li>
                ))}
              </ul>
            )}
            {page.requestId && (
              <p>
                Request ID: <code className="font-mono">{page.requestId}</code>
              </p>
            )}
          </AlertDescription>
        </Alert>
      ) : records.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No {plural} match</EmptyTitle>
            <EmptyDescription>
              {query === JSON.stringify({ filter: { and: [] } })
                ? "Add the first one, and it's listed here."
                : "Change or clear the filter to see more."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : boardBy ? (
        <RecordsBoard
          object={object}
          field={boardBy}
          records={records}
          columns={state.columns}
          directory={directory}
          complete={!page.next}
          recordHref={recordHref}
        />
      ) : (
        <RecordsTable
          object={object}
          records={records}
          columns={state.columns}
          directory={directory}
          rowActions={rowActions}
          recordHref={recordHref}
        />
      )}
      {page.ok && page.next && (
        <Button variant="outline" className="self-center" onClick={loadMore} disabled={more}>
          {more && <Spinner aria-hidden />}
          Load more
        </Button>
      )}
    </div>
  );
}
