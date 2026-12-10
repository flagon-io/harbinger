"use client";

import { PlusIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldLegend, FieldSet, FieldDescription } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { MAX_CHANNELS } from "@/lib/contacts";

type Row = { key: number; value: string; label: string };

// A contact's addresses or numbers, a row each: the value and what it is (work, home), added and taken away in place,
// the first being the primary one. The form sends each row as `name` and `name_label`, in order. errors are by row:
// the API's (emails.1.address) or the browser's own check (a phone that isn't E.164), shown under the row's field.
export function ChannelList({
  name,
  legend,
  description,
  type,
  noun,
  one,
  labels,
  initial,
  errors,
  placeholder,
}: {
  name: "email" | "phone";
  legend: string;
  description: string;
  type: "email" | "tel";
  /** one row's name, in lower case: "email" */
  noun: string;
  /** one row, with its article: "an email" */
  one: string;
  labels: readonly { value: string; label: string }[];
  initial: readonly { value: string; label: string | null }[];
  errors: (index: number) => string | undefined;
  placeholder: string;
}) {
  const blank = (key: number): Row => ({ key, value: "", label: labels[0]?.value ?? "" });
  const [rows, setRows] = useState<Row[]>(
    initial.length > 0 ? initial.map((r, i) => ({ key: i, value: r.value, label: r.label ?? "" })) : [blank(0)],
  );
  const set = (key: number, change: Partial<Row>) =>
    setRows((all) => all.map((r) => (r.key === key ? { ...r, ...change } : r)));
  const add = () => setRows((all) => [...all, blank(Math.max(-1, ...all.map((r) => r.key)) + 1)]);
  const remove = (key: number) => setRows((all) => all.filter((r) => r.key !== key));
  // Each row's place among those sent (the empty ones aren't): how the API, and the form's own check, count them.
  const sent = rows.map((_, i) => rows.slice(0, i).filter((r) => r.value.trim() !== "").length);

  return (
    <FieldSet className="gap-3">
      <FieldLegend variant="label">{legend}</FieldLegend>
      <FieldDescription>{description}</FieldDescription>
      <ul className="flex flex-col gap-3">
        {rows.map((row, i) => {
          const id = `${name}-${row.key}`;
          const error = row.value.trim() === "" ? undefined : errors(sent[i]);
          const n = i + 1;
          return (
            <li key={row.key} className="flex flex-col gap-1.5">
              <div className="flex flex-wrap items-center gap-2">
                <label htmlFor={id} className="sr-only">
                  {n === 1 ? `Primary ${noun}` : `${noun.charAt(0).toUpperCase()}${noun.slice(1)} ${n}`}
                </label>
                <Input
                  id={id}
                  name={name}
                  type={type}
                  autoComplete="off"
                  maxLength={type === "email" ? 320 : 40}
                  placeholder={placeholder}
                  value={row.value}
                  onChange={(e) => set(row.key, { value: e.target.value })}
                  aria-invalid={error ? true : undefined}
                  aria-describedby={error ? `${id}-error` : undefined}
                  className="min-w-0 flex-1 basis-48 sm:max-w-xs"
                />
                <label htmlFor={`${id}-label`} className="sr-only">
                  {n === 1 ? `What the primary ${noun} is` : `What ${noun} ${n} is`}
                </label>
                <NativeSelect
                  id={`${id}-label`}
                  name={`${name}_label`}
                  value={row.label}
                  onChange={(e) => set(row.key, { label: e.target.value })}
                  className="w-32"
                >
                  {row.label === "" && <NativeSelectOption value="">No label</NativeSelectOption>}
                  {labels.map((l) => (
                    <NativeSelectOption key={l.value} value={l.value}>
                      {l.label}
                    </NativeSelectOption>
                  ))}
                  {row.label !== "" && !labels.some((l) => l.value === row.label) && (
                    <NativeSelectOption value={row.label}>{row.label}</NativeSelectOption>
                  )}
                </NativeSelect>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={n === 1 ? `Remove the primary ${noun}` : `Remove ${noun} ${n}`}
                  onClick={() => remove(row.key)}
                >
                  <XIcon aria-hidden />
                </Button>
              </div>
              <FieldError id={`${id}-error`}>{error}</FieldError>
            </li>
          );
        })}
      </ul>
      <div>
        <Button type="button" variant="outline" size="sm" onClick={add} disabled={rows.length >= MAX_CHANNELS}>
          <PlusIcon aria-hidden data-icon="inline-start" />
          Add {rows.length === 0 ? one : `another ${noun}`}
        </Button>
      </div>
    </FieldSet>
  );
}
