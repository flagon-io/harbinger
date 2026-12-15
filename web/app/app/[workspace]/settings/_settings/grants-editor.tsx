"use client";

import { useId, useState } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Switch } from "@harbinger/ui/components/ui/switch";

import { type GrantMap, groupCount, type PermissionGroup, type Reach, reachLabel, withReach } from "@/lib/roles";

// What a role or a team grants, a permission a row, grouped by the object or resource each acts on: each with its
// reach, chosen from those it can have (none, own, team, all; or granted or not, for one that acts on no records).
// Editable, each row's reach is a select labelled by the permission, its error under it; read only, the reach is
// words. Finding a permission by its name or words, and showing only what's granted, narrow a long list. The rows
// are the page's state, saved whole by the form around it.
export function GrantsEditor({
  groups,
  value,
  onChange,
  editable,
  errors = {},
  label,
}: {
  groups: readonly PermissionGroup[];
  value: GrantMap;
  onChange?: (next: GrantMap) => void;
  editable: boolean;
  /** the API's refusal of a row, by permission */
  errors?: Record<string, string>;
  /** what the list is, for its landmark: "What this role grants" */
  label: string;
}) {
  const id = useId();
  const [find, setFind] = useState("");
  const [grantedOnly, setGrantedOnly] = useState(!editable);
  const needle = find.trim().toLowerCase();
  const shown = groups
    .map((g) => ({
      ...g,
      rows: g.rows.filter(
        (r) =>
          (!grantedOnly || r.name in value || r.name in errors) &&
          (needle === "" ||
            r.name.toLowerCase().includes(needle) ||
            r.description.toLowerCase().includes(needle) ||
            g.title.toLowerCase().includes(needle)),
      ),
    }))
    .filter((g) => g.rows.length > 0);

  return (
    <div className="flex flex-col gap-4" role="group" aria-label={label}>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-col gap-1.5 sm:w-72">
          <Label htmlFor={`${id}-find`} className="sr-only">
            Find a permission
          </Label>
          <Input
            id={`${id}-find`}
            type="search"
            placeholder="Find a permission"
            value={find}
            onChange={(e) => setFind(e.target.value)}
          />
        </div>
        <div className="flex items-center gap-2">
          <Switch id={`${id}-granted`} checked={grantedOnly} onCheckedChange={setGrantedOnly} />
          <Label htmlFor={`${id}-granted`}>Only what&apos;s granted</Label>
        </div>
      </div>
      {shown.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>{grantedOnly && needle === "" ? "Nothing granted" : "No permission matches"}</EmptyTitle>
            <EmptyDescription>
              {grantedOnly && needle === ""
                ? editable
                  ? "Turn off Only what's granted to choose what to grant."
                  : "It grants no permissions."
                : "Try other words, or a permission's name, such as members:manage."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        shown.map((g) => {
          const heading = `${id}-${g.key}`;
          return (
            <section key={g.key} aria-labelledby={heading} className="rounded-lg border">
              <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
                <h3 id={heading} className="text-sm font-semibold">
                  {g.title}
                </h3>
                {g.app ? (
                  <Badge variant="outline" className="font-mono">
                    {g.app}
                  </Badge>
                ) : (
                  <Badge variant="secondary">Workspace</Badge>
                )}
                <span className="ms-auto text-xs text-muted-foreground">{groupCount(g, value)} granted</span>
              </div>
              <ul className="flex flex-col">
                {g.rows.map((r) => {
                  const control = `${id}-${r.name}`;
                  const reach: Reach = value[r.name] ?? "none";
                  const error = errors[r.name];
                  return (
                    <li
                      key={r.name}
                      className="flex flex-col gap-2 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:items-center sm:justify-between sm:gap-4"
                    >
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <label htmlFor={editable ? control : undefined} className="text-sm font-medium">
                          {r.label}{" "}
                          <code className="font-mono text-xs font-normal break-all text-muted-foreground">
                            {r.name}
                          </code>
                        </label>
                        <p id={`${control}-description`} className="text-sm text-pretty text-muted-foreground">
                          {r.description}
                        </p>
                        {error && (
                          <p id={`${control}-error`} className="text-sm text-destructive">
                            {error}
                          </p>
                        )}
                      </div>
                      {editable ? (
                        <NativeSelect
                          id={control}
                          size="sm"
                          className="shrink-0 sm:w-36"
                          aria-describedby={`${control}-description${error ? ` ${control}-error` : ""}`}
                          aria-invalid={error ? true : undefined}
                          value={reach}
                          onChange={(e) => onChange?.(withReach(value, r.name, e.target.value as Reach))}
                        >
                          {r.reaches.map((option) => (
                            <NativeSelectOption key={option} value={option}>
                              {reachLabel(option, r.onRecords)}
                            </NativeSelectOption>
                          ))}
                        </NativeSelect>
                      ) : (
                        <span className="shrink-0 text-sm sm:w-36 sm:text-end">{reachLabel(reach, r.onRecords)}</span>
                      )}
                    </li>
                  );
                })}
              </ul>
            </section>
          );
        })
      )}
    </div>
  );
}
