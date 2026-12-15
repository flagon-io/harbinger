"use client";

import {
  ArrowDownIcon,
  ArrowDownUpIcon,
  ArrowUpIcon,
  Columns3Icon,
  KanbanIcon,
  ListIcon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { useId } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from "@harbinger/ui/components/ui/popover";
import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

import { MAX_SORTS, type SortKey } from "@/lib/filters";
import type { ObjectField } from "@/lib/objects";
import type { Column, Layout } from "@/lib/views";

// The list's sort, columns and layout: each a small control beside the filter, editing the list's state.

/** The sort: up to five fields, each ascending or descending, applied in order; none is the object's own order. */
export function SortPicker({
  fields,
  sort,
  onChange,
}: {
  fields: readonly ObjectField[];
  sort: readonly SortKey[];
  onChange: (sort: SortKey[]) => void;
}) {
  const unused = fields.filter((f) => !sort.some((s) => s.field === f.key));
  const label = (key: string) => fields.find((f) => f.key === key)?.label ?? `${key} (missing)`;
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" size="sm" />}>
        <ArrowDownUpIcon aria-hidden data-icon="inline-start" />
        Sort
        {sort.length > 0 && (
          <Badge variant="secondary" aria-label={`by ${sort.length} ${sort.length === 1 ? "field" : "fields"}`}>
            {sort.length}
          </Badge>
        )}
      </PopoverTrigger>
      <PopoverContent align="start" className="flex w-96 max-w-[calc(100vw-2rem)] flex-col gap-3">
        <PopoverTitle>Sort</PopoverTitle>
        {sort.length === 0 && (
          <p className="text-sm text-muted-foreground">Newest first, unless the object says otherwise.</p>
        )}
        <ol className="flex flex-col gap-2">
          {sort.map((s, i) => (
            <li key={s.field} className="flex items-center gap-1.5" aria-label={`Sort ${i + 1}: ${label(s.field)}`}>
              <span className="w-12 text-sm text-muted-foreground">{i === 0 ? "By" : "Then"}</span>
              <NativeSelect
                size="sm"
                aria-label={`Sort ${i + 1}, field`}
                value={s.field}
                onChange={(e) => onChange(sort.map((x, j) => (j === i ? { ...x, field: e.target.value } : x)))}
              >
                {!fields.some((f) => f.key === s.field) && (
                  <NativeSelectOption value={s.field}>{label(s.field)}</NativeSelectOption>
                )}
                {fields
                  .filter((f) => f.key === s.field || unused.includes(f))
                  .map((f) => (
                    <NativeSelectOption key={f.key} value={f.key}>
                      {f.label}
                    </NativeSelectOption>
                  ))}
              </NativeSelect>
              <NativeSelect
                size="sm"
                aria-label={`Sort ${i + 1}, direction`}
                value={s.desc ? "desc" : "asc"}
                onChange={(e) =>
                  onChange(sort.map((x, j) => (j === i ? { ...x, desc: e.target.value === "desc" } : x)))
                }
              >
                <NativeSelectOption value="asc">Ascending</NativeSelectOption>
                <NativeSelectOption value="desc">Descending</NativeSelectOption>
              </NativeSelect>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Remove sort by ${label(s.field)}`}
                onClick={() => onChange(sort.filter((_, j) => j !== i))}
              >
                <XIcon aria-hidden />
              </Button>
            </li>
          ))}
        </ol>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={sort.length >= MAX_SORTS || unused.length === 0}
            onClick={() => onChange([...sort, { field: unused[0].key, desc: false }])}
          >
            <PlusIcon aria-hidden data-icon="inline-start" />
            Add sort
          </Button>
          {sort.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => onChange([])}>
              Clear
            </Button>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}

/** The columns: which fields the list shows, in order, moved up and down by buttons, so the keyboard can too. */
export function ColumnsPicker({
  fields,
  columns,
  onChange,
}: {
  fields: readonly ObjectField[];
  columns: readonly Column[];
  onChange: (columns: Column[]) => void;
}) {
  const id = useId();
  const shown = columns.map((c) => c.field);
  // Shown ones first, in their order, then the rest in the object's.
  const ordered = [
    ...shown.map((key) => fields.find((f) => f.key === key) ?? ({ key, label: `${key} (missing)` } as ObjectField)),
    ...fields.filter((f) => !shown.includes(f.key)),
  ];
  const move = (i: number, by: number) => {
    const next = [...columns];
    const [c] = next.splice(i, 1);
    next.splice(i + by, 0, c);
    onChange(next);
  };
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" size="sm" />}>
        <Columns3Icon aria-hidden data-icon="inline-start" />
        Columns
      </PopoverTrigger>
      <PopoverContent align="start" className="flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-3">
        <PopoverTitle>Columns</PopoverTitle>
        <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto">
          {ordered.map((f) => {
            const i = shown.indexOf(f.key);
            return (
              <li key={f.key} className="flex items-center gap-2">
                <Checkbox
                  id={`${id}-${f.key}`}
                  checked={i !== -1}
                  disabled={i !== -1 && shown.length === 1}
                  onCheckedChange={(on) =>
                    onChange(on ? [...columns, { field: f.key }] : columns.filter((c) => c.field !== f.key))
                  }
                />
                <Label htmlFor={`${id}-${f.key}`} className="flex-1 font-normal">
                  {f.label}
                </Label>
                {i !== -1 && (
                  <>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={`Move ${f.label} earlier`}
                      disabled={i === 0}
                      onClick={() => move(i, -1)}
                    >
                      <ArrowUpIcon aria-hidden />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={`Move ${f.label} later`}
                      disabled={i === shown.length - 1}
                      onClick={() => move(i, 1)}
                    >
                      <ArrowDownIcon aria-hidden />
                    </Button>
                  </>
                )}
              </li>
            );
          })}
        </ul>
      </PopoverContent>
    </Popover>
  );
}

/** The layout: a list, or a board by one of the object's select or status fields. */
export function LayoutPicker({
  layout,
  boardFields,
  onChange,
}: {
  layout: Layout;
  boardFields: readonly ObjectField[];
  onChange: (layout: Layout) => void;
}) {
  const board = layout.type === "board";
  return (
    <div className="flex items-center gap-1.5">
      <ToggleGroup
        variant="outline"
        size="sm"
        aria-label="Layout"
        value={[layout.type]}
        onValueChange={(value: string[]) => {
          const type = value[0];
          if (type === "list") {
            onChange({ type: "list" });
          } else if (type === "board" && boardFields[0]) {
            onChange({ type: "board", field: layout.field ?? boardFields[0].key });
          }
        }}
      >
        <ToggleGroupItem value="list" aria-label="List">
          <ListIcon aria-hidden />
        </ToggleGroupItem>
        <ToggleGroupItem value="board" aria-label="Board" disabled={boardFields.length === 0}>
          <KanbanIcon aria-hidden />
        </ToggleGroupItem>
      </ToggleGroup>
      {board && (
        <NativeSelect
          size="sm"
          aria-label="Board columns by"
          value={layout.field ?? ""}
          onChange={(e) => onChange({ type: "board", field: e.target.value })}
        >
          {boardFields.map((f) => (
            <NativeSelectOption key={f.key} value={f.key}>
              By {f.label.toLowerCase()}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </div>
  );
}
