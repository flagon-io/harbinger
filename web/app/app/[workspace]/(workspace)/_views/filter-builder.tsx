"use client";

import { FilterIcon, ListPlusIcon, PlusIcon, XIcon } from "lucide-react";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

import {
  type FilterState,
  type Join,
  type Names,
  type Rule,
  type RuleGroup,
  describe,
  isComplete,
  newRule,
  operatorLabel,
  operatorsFor,
  ruleCount,
  valueKind,
  withOperator,
} from "@/lib/filters";
import type { FieldType, ObjectField } from "@/lib/objects";

import { ValueInput } from "./value-input";

type Choice = { key: string; label: string };

/** The most conditions a filter takes (the filter language's limit). */
const MAX_RULES = 50;

// The list's filter builder: conditions on the object's filterable fields, each an operator its type takes and the
// value that operator needs, combined by all or any, with groups of their own one level down. It edits the list's
// state as it goes; the list runs what's complete. Under the button, what's set reads as chips, each removable.
export function FilterBuilder({
  workspaceId,
  fields,
  catalog,
  state,
  onChange,
  members,
  teams,
  locked,
}: {
  workspaceId: string;
  fields: readonly ObjectField[];
  catalog: readonly FieldType[];
  state: FilterState;
  onChange: (state: FilterState) => void;
  members: readonly Choice[];
  teams: readonly Choice[];
  /** Set when the view's filter is more than the builder shows: it's kept as it is, and can only be cleared. */
  locked?: boolean;
}) {
  const id = () => crypto.randomUUID();
  const count = ruleCount(state);
  const first = fields[0];

  const setItem = (itemId: string, item: Rule | RuleGroup | undefined) =>
    onChange({
      ...state,
      items: state.items.flatMap((i) => (i.id === itemId ? (item ? [item] : []) : [i])),
    });
  const add = (item: Rule | RuleGroup) => onChange({ ...state, items: [...state.items, item] });

  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" size="sm" />}>
        <FilterIcon aria-hidden data-icon="inline-start" />
        Filter
        {count > 0 && (
          <Badge variant="secondary" aria-label={`${count} ${count === 1 ? "condition" : "conditions"}`}>
            {count}
          </Badge>
        )}
      </PopoverTrigger>
      <PopoverContent align="start" className="flex w-[min(44rem,calc(100vw-2rem))] flex-col gap-3">
        <PopoverTitle>Filter</PopoverTitle>
        {locked ? (
          <p className="text-sm text-muted-foreground">
            This view&apos;s filter says more than the builder shows, so it&apos;s kept as the view has it. Clear it to
            build another.
          </p>
        ) : (
          <>
            {state.items.length === 0 ? (
              <p className="text-sm text-muted-foreground">No conditions: every record is listed.</p>
            ) : (
              <JoinSelect label="Records match" join={state.join} onChange={(join) => onChange({ ...state, join })} />
            )}
            <ol className="flex flex-col gap-2">
              {state.items.map((item, i) => (
                <li key={item.id}>
                  {item.kind === "rule" ? (
                    <RuleRow
                      workspaceId={workspaceId}
                      index={i + 1}
                      rule={item}
                      fields={fields}
                      catalog={catalog}
                      members={members}
                      teams={teams}
                      onChange={(r) => setItem(item.id, r)}
                    />
                  ) : (
                    <fieldset className="flex flex-col gap-2 rounded-md border p-2">
                      <legend className="sr-only">Group {i + 1}</legend>
                      <div className="flex items-center justify-between gap-2">
                        <JoinSelect
                          label="Within this group, match"
                          join={item.join}
                          onChange={(join) => setItem(item.id, { ...item, join })}
                        />
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Remove group ${i + 1}`}
                          onClick={() => setItem(item.id, undefined)}
                        >
                          <XIcon aria-hidden />
                        </Button>
                      </div>
                      <ol className="flex flex-col gap-2">
                        {item.rules.map((rule, j) => (
                          <li key={rule.id}>
                            <RuleRow
                              workspaceId={workspaceId}
                              index={`${i + 1}.${j + 1}`}
                              rule={rule}
                              fields={fields}
                              catalog={catalog}
                              members={members}
                              teams={teams}
                              onChange={(r) =>
                                setItem(item.id, {
                                  ...item,
                                  rules: item.rules.flatMap((x) => (x.id === rule.id ? (r ? [r] : []) : [x])),
                                })
                              }
                            />
                          </li>
                        ))}
                      </ol>
                      {first && (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="self-start"
                          disabled={count >= MAX_RULES}
                          onClick={() =>
                            setItem(item.id, { ...item, rules: [...item.rules, newRule(id(), first, catalog)] })
                          }
                        >
                          <PlusIcon aria-hidden data-icon="inline-start" />
                          Add a condition to the group
                        </Button>
                      )}
                    </fieldset>
                  )}
                </li>
              ))}
            </ol>
          </>
        )}
        <div className="flex flex-wrap gap-2">
          {!locked && first && (
            <>
              <Button
                variant="outline"
                size="sm"
                disabled={count >= MAX_RULES}
                onClick={() => add(newRule(id(), first, catalog))}
              >
                <PlusIcon aria-hidden data-icon="inline-start" />
                Add condition
              </Button>
              <Button
                variant="ghost"
                size="sm"
                disabled={count >= MAX_RULES}
                onClick={() =>
                  add({
                    kind: "group",
                    id: id(),
                    join: state.join === "and" ? "or" : "and",
                    rules: [newRule(id(), first, catalog)],
                  })
                }
              >
                <ListPlusIcon aria-hidden data-icon="inline-start" />
                Add group
              </Button>
            </>
          )}
          {(count > 0 || locked) && (
            <Button variant="ghost" size="sm" onClick={() => onChange({ join: "and", items: [] })}>
              Clear
            </Button>
          )}
        </div>
        {!first && <p className="text-sm text-muted-foreground">This object has no fields a list can filter by.</p>}
      </PopoverContent>
    </Popover>
  );
}

function JoinSelect({ label, join, onChange }: { label: string; join: Join; onChange: (join: Join) => void }) {
  return (
    <label className="flex items-center gap-2 text-sm">
      {label}
      <NativeSelect size="sm" value={join} onChange={(e) => onChange(e.target.value as Join)}>
        <NativeSelectOption value="and">all of these</NativeSelectOption>
        <NativeSelectOption value="or">any of these</NativeSelectOption>
      </NativeSelect>
    </label>
  );
}

/** One condition: its field, its operator (its type's), its value, and a button to remove it. */
function RuleRow({
  workspaceId,
  index,
  rule,
  fields,
  catalog,
  members,
  teams,
  onChange,
}: {
  workspaceId: string;
  index: number | string;
  rule: Rule;
  fields: readonly ObjectField[];
  catalog: readonly FieldType[];
  members: readonly Choice[];
  teams: readonly Choice[];
  onChange: (rule: Rule | undefined) => void;
}) {
  const field = fields.find((f) => f.key === rule.field);
  const ops = field ? operatorsFor(field, catalog) : [];
  const kind = field ? valueKind(field.type, rule.op) : undefined;
  const label = `Condition ${index}`;
  return (
    <div className="flex flex-wrap items-start gap-1.5" role="group" aria-label={label}>
      <NativeSelect
        size="sm"
        aria-label={`${label}, field`}
        value={rule.field}
        onChange={(e) => {
          const f = fields.find((x) => x.key === e.target.value);
          if (f) {
            onChange({ ...newRule(rule.id, f, catalog) });
          }
        }}
      >
        {!field && <NativeSelectOption value={rule.field}>{rule.field} (missing)</NativeSelectOption>}
        {fields.map((f) => (
          <NativeSelectOption key={f.key} value={f.key}>
            {f.label}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      {field && (
        <NativeSelect
          size="sm"
          aria-label={`${label}, operator`}
          value={rule.op}
          onChange={(e) => onChange(withOperator(rule, field.type, e.target.value))}
        >
          {!ops.includes(rule.op) && <NativeSelectOption value={rule.op}>{rule.op}</NativeSelectOption>}
          {ops.map((op) => (
            <NativeSelectOption key={op} value={op}>
              {operatorLabel(op, field.type)}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
      {field && kind && (
        <ValueInput
          key={`${rule.field}:${rule.op}`}
          workspaceId={workspaceId}
          field={field}
          kind={kind}
          value={rule.value}
          onChange={(value) => onChange({ ...rule, value })}
          label={`${label}, value`}
          members={members}
          teams={teams}
        />
      )}
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={`Remove condition ${index}`}
        onClick={() => onChange(undefined)}
      >
        <XIcon aria-hidden />
      </Button>
    </div>
  );
}

/** What the filter says, as chips under its button: each complete condition, and each group as one, removable. */
export function FilterChips({
  state,
  fields,
  names,
  onChange,
}: {
  state: FilterState;
  fields: readonly ObjectField[];
  names: Names;
  onChange: (state: FilterState) => void;
}) {
  const fieldOf = (key: string) => fields.find((f) => f.key === key);
  const complete = (r: Rule) => {
    const f = fieldOf(r.field);
    return f !== undefined && isComplete(r, f.type);
  };
  const chips = state.items.flatMap((item) => {
    if (item.kind === "rule") {
      return complete(item) ? [{ id: item.id, text: describe(item, fieldOf(item.field), names) }] : [];
    }
    const parts = item.rules.filter(complete).map((r) => describe(r, fieldOf(r.field), names));
    if (parts.length === 0) {
      return [];
    }
    const text = parts.length === 1 ? parts[0] : `${item.join === "and" ? "All" : "Any"} of: ${parts.join("; ")}`;
    return [{ id: item.id, text }];
  });
  if (chips.length === 0) {
    return null;
  }
  return (
    <ul
      aria-label={`Filtered by ${state.join === "and" ? "all" : "any"} of`}
      className="flex flex-wrap items-center gap-1.5"
    >
      {chips.map((chip, i) => (
        <li key={chip.id} className="flex items-center gap-1">
          {i > 0 && (
            <span aria-hidden className="text-xs text-muted-foreground">
              {state.join === "and" ? "and" : "or"}
            </span>
          )}
          <Badge variant="secondary" className="h-7 gap-1 pr-0.5 font-normal">
            <span className="max-w-72 truncate">{chip.text}</span>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={`Remove ${chip.text}`}
              onClick={() => onChange({ ...state, items: state.items.filter((x) => x.id !== chip.id) })}
            >
              <XIcon aria-hidden />
            </Button>
          </Badge>
        </li>
      ))}
    </ul>
  );
}
