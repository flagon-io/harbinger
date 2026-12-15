"use client";

import { useEffect, useId, useState } from "react";

import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { CATEGORIES, UNITS, type ValueKind, categoryLabel, choicesOf } from "@/lib/filters";
import type { ObjectField } from "@/lib/objects";

import { referenceChoices } from "./actions";

/** A choice a value input offers: its value and what it's called. */
type Choice = { key: string; label: string };

/**
 * A condition's value, its input chosen by what the operator takes on the field's type (filters' valueKind): text, a
 * number, a date or a number of days from today, a span of days to years, choices, members, teams or records, money.
 * Each control is labelled for the condition it's in (`label`), so a screen reader says which value it is.
 */
export function ValueInput({
  workspaceId,
  field,
  kind,
  value,
  onChange,
  label,
  members,
  teams,
}: {
  workspaceId: string;
  field: ObjectField;
  kind: ValueKind;
  value: unknown;
  onChange: (value: unknown) => void;
  label: string;
  members: readonly Choice[];
  teams: readonly Choice[];
}) {
  switch (kind) {
    case "none":
      return null;
    case "text":
      return <TextValue label={label} value={value} onChange={onChange} type={field.type} />;
    case "texts":
    case "currencies":
      return (
        <Input
          aria-label={`${label}, separated by commas`}
          className="h-8 min-w-40 flex-1"
          placeholder={kind === "currencies" ? "USD, EUR" : "One, another"}
          defaultValue={Array.isArray(value) ? value.join(", ") : ""}
          onChange={(e) => {
            const parts = e.target.value
              .split(",")
              .map((s) => s.trim())
              .filter((s) => s !== "");
            onChange(kind === "currencies" ? parts.map((s) => s.toUpperCase()) : parts);
          }}
        />
      );
    case "number":
      return <NumberValue label={label} type={field.type} value={value} onChange={onChange} />;
    case "number_range": {
      const [from, to] = Array.isArray(value) ? value : [];
      return (
        <span className="flex items-center gap-1">
          <NumberValue label={`${label}, from`} type={field.type} value={from} onChange={(v) => onChange([v, to])} />
          <span className="text-sm text-muted-foreground">and</span>
          <NumberValue label={`${label}, to`} type={field.type} value={to} onChange={(v) => onChange([from, v])} />
        </span>
      );
    }
    case "date":
      return <DateValue label={label} type={field.type} value={value} onChange={onChange} relative />;
    case "date_range": {
      const [from, to] = Array.isArray(value) ? value : [];
      return (
        <span className="flex items-center gap-1">
          <DateValue label={`${label}, from`} type={field.type} value={from} onChange={(v) => onChange([v, to])} />
          <span className="text-sm text-muted-foreground">and</span>
          <DateValue label={`${label}, to`} type={field.type} value={to} onChange={(v) => onChange([from, v])} />
        </span>
      );
    }
    case "relative": {
      const span = (value ?? {}) as { count?: number; unit?: string };
      return (
        <span className="flex items-center gap-1">
          <Input
            aria-label={`${label}, how many`}
            type="number"
            min={1}
            max={1000}
            className="h-8 w-20"
            value={span.count ?? ""}
            onChange={(e) => onChange({ ...span, count: e.target.value === "" ? undefined : Number(e.target.value) })}
          />
          <NativeSelect
            size="sm"
            aria-label={`${label}, unit`}
            value={span.unit ?? "day"}
            onChange={(e) => onChange({ ...span, unit: e.target.value })}
          >
            {UNITS.map((u) => (
              <NativeSelectOption key={u} value={u}>
                {span.count === 1 ? u : `${u}s`}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </span>
      );
    }
    case "option":
      return <OneOf label={label} choices={choicesOf(field)} value={value} onChange={onChange} />;
    case "options":
      return <ManyOf label={label} choices={choicesOf(field)} value={value} onChange={onChange} />;
    case "categories":
      return (
        <ManyOf
          label={label}
          choices={CATEGORIES.map((c) => ({ key: c, label: categoryLabel(c) }))}
          value={value}
          onChange={onChange}
        />
      );
    case "boolean":
      return (
        <OneOf
          label={label}
          choices={[
            { key: "true", label: "Yes" },
            { key: "false", label: "No" },
          ]}
          value={value === undefined ? undefined : String(value)}
          onChange={(v) => onChange(v === undefined ? undefined : v === "true")}
        />
      );
    case "member":
      return <OneOf label={label} choices={members} value={value} onChange={onChange} />;
    case "members":
      return <ManyOf label={label} choices={members} value={value} onChange={onChange} />;
    case "team":
      return <OneOf label={label} choices={teams} value={value} onChange={onChange} />;
    case "teams":
      return <ManyOf label={label} choices={teams} value={value} onChange={onChange} />;
    case "reference":
    case "references":
      return (
        <ReferenceValue
          workspaceId={workspaceId}
          field={field}
          many={kind === "references"}
          label={label}
          value={value}
          onChange={onChange}
        />
      );
    case "money":
      return <MoneyValue label={label} field={field} value={value} onChange={onChange} />;
    case "money_range": {
      const [from, to] = Array.isArray(value) ? (value as Money[]) : [];
      return (
        <span className="flex items-center gap-1">
          <MoneyValue label={`${label}, from`} field={field} value={from} onChange={(v) => onChange([v, to])} />
          <span className="text-sm text-muted-foreground">and</span>
          <MoneyValue label={`${label}, to`} field={field} value={to} onChange={(v) => onChange([from, v])} />
        </span>
      );
    }
  }
}

function TextValue({
  label,
  value,
  onChange,
  type,
}: {
  label: string;
  value: unknown;
  onChange: (v: unknown) => void;
  type: string;
}) {
  return (
    <Input
      aria-label={label}
      className="h-8 min-w-40 flex-1"
      type={type === "email" ? "text" : "search"}
      maxLength={1000}
      value={typeof value === "string" ? value : ""}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

/** A whole number is a JSON number; a decimal, a percentage, a duration's seconds as their types take them. */
function NumberValue({
  label,
  type,
  value,
  onChange,
}: {
  label: string;
  type: string;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const whole = type === "number" || type === "duration";
  return (
    <Input
      aria-label={label}
      type="number"
      step={whole ? 1 : "any"}
      className="h-8 w-28"
      value={value === undefined || value === null ? "" : String(value)}
      onChange={(e) => {
        const raw = e.target.value;
        onChange(raw === "" ? undefined : whole ? Number(raw) : raw);
      }}
    />
  );
}

/**
 * A date, or a number of days from today ({"today": n}), so "before today" stays true tomorrow. A date and time's
 * day is its midnight in UTC.
 */
function DateValue({
  label,
  type,
  value,
  onChange,
  relative = false,
}: {
  label: string;
  type: string;
  value: unknown;
  onChange: (v: unknown) => void;
  relative?: boolean;
}) {
  const today = typeof value === "object" && value !== null && "today" in value;
  const day = typeof value === "string" ? value.slice(0, 10) : "";
  const asValue = (d: string) => (d === "" ? undefined : type === "datetime" ? `${d}T00:00:00Z` : d);
  return (
    <span className="flex items-center gap-1">
      {relative && (
        <NativeSelect
          size="sm"
          aria-label={`${label}, a date or days from today`}
          value={today ? "today" : "date"}
          onChange={(e) => onChange(e.target.value === "today" ? { today: 0 } : undefined)}
        >
          <NativeSelectOption value="date">a date</NativeSelectOption>
          <NativeSelectOption value="today">days from today</NativeSelectOption>
        </NativeSelect>
      )}
      {today ? (
        <Input
          aria-label={`${label}, days from today (negative for days ago)`}
          type="number"
          min={-36500}
          max={36500}
          className="h-8 w-24"
          value={(value as { today: number }).today}
          onChange={(e) => onChange({ today: e.target.value === "" ? 0 : Math.trunc(Number(e.target.value)) })}
        />
      ) : (
        <Input
          aria-label={label}
          type="date"
          className="h-8 w-40"
          value={day}
          onChange={(e) => onChange(asValue(e.target.value))}
        />
      )}
    </span>
  );
}

function OneOf({
  label,
  choices,
  value,
  onChange,
}: {
  label: string;
  choices: readonly Choice[];
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const known = typeof value === "string" ? value : "";
  return (
    <NativeSelect
      size="sm"
      aria-label={label}
      value={known}
      onChange={(e) => onChange(e.target.value === "" ? undefined : e.target.value)}
    >
      <NativeSelectOption value="">Choose…</NativeSelectOption>
      {choices.map((c) => (
        <NativeSelectOption key={c.key} value={c.key}>
          {c.label}
        </NativeSelectOption>
      ))}
      {known !== "" && !choices.some((c) => c.key === known) && (
        <NativeSelectOption value={known}>{known}</NativeSelectOption>
      )}
    </NativeSelect>
  );
}

/** Several choices, as a group of checkboxes named for the condition. */
function ManyOf({
  label,
  choices,
  value,
  onChange,
}: {
  label: string;
  choices: readonly Choice[];
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const id = useId();
  const chosen = Array.isArray(value) ? (value as string[]) : [];
  if (choices.length === 0) {
    return <span className="text-sm text-muted-foreground">Nothing to choose from.</span>;
  }
  return (
    <fieldset className="flex max-h-40 min-w-40 flex-col gap-1.5 overflow-y-auto">
      <legend className="sr-only">{label}</legend>
      {choices.map((c, i) => (
        <span key={c.key} className="flex items-center gap-2">
          <Checkbox
            id={`${id}-${i}`}
            checked={chosen.includes(c.key)}
            onCheckedChange={(on) => onChange(on ? [...chosen, c.key] : chosen.filter((k) => k !== c.key))}
          />
          <Label htmlFor={`${id}-${i}`} className="font-normal">
            {c.label}
          </Label>
        </span>
      ))}
    </fieldset>
  );
}

type Money = { amount?: string; currency?: string };

function MoneyValue({
  label,
  field,
  value,
  onChange,
}: {
  label: string;
  field: ObjectField;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const fallback = typeof field.settings?.currency === "string" ? field.settings.currency : "";
  const money = (value ?? {}) as Money;
  const currency = money.currency ?? fallback;
  return (
    <span className="flex items-center gap-1">
      <Input
        aria-label={`${label}, amount`}
        inputMode="decimal"
        className="h-8 w-28"
        value={money.amount ?? ""}
        onChange={(e) => onChange({ amount: e.target.value.trim(), currency })}
      />
      <Input
        aria-label={`${label}, currency`}
        className="h-8 w-16 uppercase"
        maxLength={3}
        value={currency}
        onChange={(e) => onChange({ amount: money.amount ?? "", currency: e.target.value.toUpperCase() })}
      />
    </span>
  );
}

/**
 * A record of the object a reference points at, chosen from its newest hundred when it's one of the workspace's own
 * objects, or given by its ID when it's an app's. The value is the reference's own form, {"object", "id"}.
 */
function ReferenceValue({
  workspaceId,
  field,
  many,
  label,
  value,
  onChange,
}: {
  workspaceId: string;
  field: ObjectField;
  many: boolean;
  label: string;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const targets = Array.isArray(field.settings?.targets) ? (field.settings.targets as string[]) : [];
  const target = targets[0] ?? "";
  const [choices, setChoices] = useState<Choice[] | null>();
  useEffect(() => {
    let live = true;
    void referenceChoices(workspaceId, target).then((c) => {
      if (live) {
        setChoices(c ? c.map(({ id, label: l }) => ({ key: id, label: l })) : null);
      }
    });
    return () => {
      live = false;
    };
  }, [workspaceId, target]);
  const toRef = (id: string) => ({ object: target, id });
  const ids = (Array.isArray(value) ? value : value ? [value] : []).map((v) => (v as { id: string }).id);
  if (choices === undefined) {
    return <span className="text-sm text-muted-foreground">Loading records…</span>;
  }
  if (choices === null) {
    return (
      <Input
        aria-label={`${label}, the record's ID`}
        className="h-8 w-64 font-mono"
        spellCheck={false}
        defaultValue={ids.join(", ")}
        onChange={(e) => {
          const list = e.target.value
            .split(",")
            .map((s) => s.trim())
            .filter((s) => s !== "")
            .map(toRef);
          onChange(many ? list : list[0]);
        }}
      />
    );
  }
  return many ? (
    <ManyOf label={label} choices={choices} value={ids} onChange={(v) => onChange((v as string[]).map(toRef))} />
  ) : (
    <OneOf
      label={label}
      choices={choices}
      value={ids[0]}
      onChange={(v) => onChange(typeof v === "string" ? toRef(v) : undefined)}
    />
  );
}
