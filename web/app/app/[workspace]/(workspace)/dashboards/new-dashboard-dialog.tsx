"use client";

import { PlusIcon, Trash2Icon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { newTypeId } from "@harbinger/config/typeid";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOptGroup, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import {
  checkCards,
  type DashboardCard,
  fromMeasureChoice,
  measureChoice,
  RANGES,
  type Range,
  rangeLabel,
  type ReportDefinition,
} from "@/lib/reports";

import { createDashboard, reportChoices } from "./actions";
import type { WriteResult } from "./write-result";

/** A card as the form holds it: its measure as one choice ("report:measure"), its grouping ("" for none), its range. */
type Draft = { key: number; measure: string; group_by: string; range: Range };

const blank = (key: number): Draft => ({ key, measure: "", group_by: "", range: "last_30_days" });

// Making a dashboard of one's own: its name, then its cards, each one number from a report (its measures, by report),
// over a range up to today, and grouped if a small chart of it is wanted. The reports are asked for as it opens. Made
// as an offline client makes it: the dashboard's ID made here (a TypeID over a UUIDv7) and an Idempotency-Key, both
// kept for a retry of the same thing, so a double submit makes one dashboard. Once it's made, it's shown.
export function NewDashboardDialog({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [reports, setReports] = useState<ReportDefinition[]>();
  const [name, setName] = useState("");
  const [cards, setCards] = useState<Draft[]>([blank(0)]);
  const [result, setResult] = useState<WriteResult>();
  const id = useRef<string | null>(null);
  const last = useRef<{ body: string; key: string } | null>(null);
  const nextKey = useRef(1);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function begin() {
    setResult(undefined);
    setName("");
    setCards([blank(0)]);
    id.current = null;
    last.current = null;
    setOpen(true);
    const res = await reportChoices(workspaceId);
    if (res.ok) {
      setReports(res.reports);
    } else {
      setResult(res);
    }
  }

  const reportOf = (d: Draft) => {
    const choice = fromMeasureChoice(d.measure);
    return choice ? reports?.find((r) => r.key === choice.report) : undefined;
  };
  const change = (key: number, patch: Partial<Draft>) =>
    setCards((all) => all.map((c) => (c.key === key ? { ...c, ...patch } : c)));

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const built: DashboardCard[] = cards.map((d) => {
      const choice = fromMeasureChoice(d.measure);
      return {
        report: choice?.report ?? "",
        measure: choice?.measure ?? "",
        group_by: d.group_by === "" ? null : d.group_by,
        range: d.range,
      };
    });
    const errors: Record<string, string> = {};
    if (name.trim() === "") errors.name = "Name the dashboard.";
    const checked = checkCards(built, reports ?? []);
    if (!checked.ok) Object.assign(errors, checked.errors);
    if (Object.keys(errors).length > 0) {
      setResult({ ok: false, message: "Check the fields marked.", errors });
      return;
    }
    id.current ??= newTypeId("dash");
    const body = { id: id.current, name: name.trim(), cards: built };
    const text = JSON.stringify(body);
    if (!last.current || last.current.body !== text) {
      last.current = { body: text, key: crypto.randomUUID() };
    }
    setPending(true);
    // On success the action goes on to the dashboard; only what went wrong comes back.
    const res = await createDashboard(slug, workspaceId, body, last.current.key);
    setPending(false);
    setResult(res);
  }

  return (
    <>
      <Button ref={opener} size="sm" onClick={begin}>
        <PlusIcon aria-hidden data-icon="inline-start" />
        New dashboard
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4" aria-busy={!reports}>
            <DialogHeader>
              <DialogTitle>New dashboard</DialogTitle>
              <DialogDescription>
                Your own screen of numbers, each one from a report. Only you see it.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The dashboard wasn't made"
              message={failed && formMessage(failed, ["name", "cards"])}
              requestId={failed?.requestId}
            />
            {!reports ? (
              !failed && (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Spinner aria-hidden />
                  Loading the reports…
                </p>
              )
            ) : (
              <>
                <FormField id="new-dashboard-name" label="Name" error={errorFor(failed?.errors, "name")}>
                  {(control) => (
                    <Input
                      {...control}
                      name="name"
                      required
                      maxLength={100}
                      autoComplete="off"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                    />
                  )}
                </FormField>
                <fieldset className="flex flex-col gap-4">
                  <legend className="mb-2 text-sm font-medium">Cards</legend>
                  {errorFor(failed?.errors, "cards") && (
                    <p className="text-sm text-destructive">{errorFor(failed?.errors, "cards")}</p>
                  )}
                  {cards.map((d, i) => {
                    const report = reportOf(d);
                    return (
                      <div key={d.key} className="grid gap-3 rounded-lg border p-3 sm:grid-cols-[2fr_1fr_1fr_auto]">
                        <FormField
                          id={`card-${d.key}-measure`}
                          label={`Card ${i + 1}: number`}
                          error={
                            errorFor(failed?.errors, `cards.${i}.report`) ??
                            errorFor(failed?.errors, `cards.${i}.measure`)
                          }
                        >
                          {(control) => (
                            <NativeSelect
                              {...control}
                              required
                              value={d.measure}
                              onChange={(e) => change(d.key, { measure: e.target.value, group_by: "" })}
                              className="w-full"
                            >
                              <NativeSelectOption value="">Choose a number</NativeSelectOption>
                              {reports.map((r) => (
                                <NativeSelectOptGroup key={r.key} label={r.name}>
                                  {r.measures.map((m) => (
                                    <NativeSelectOption key={m.key} value={measureChoice(r.key, m.key)}>
                                      {m.label}
                                    </NativeSelectOption>
                                  ))}
                                </NativeSelectOptGroup>
                              ))}
                            </NativeSelect>
                          )}
                        </FormField>
                        <FormField
                          id={`card-${d.key}-range`}
                          label="Range"
                          error={errorFor(failed?.errors, `cards.${i}.range`)}
                        >
                          {(control) => (
                            <NativeSelect
                              {...control}
                              value={d.range}
                              onChange={(e) => change(d.key, { range: e.target.value as Range })}
                              className="w-full"
                            >
                              {RANGES.map((r) => (
                                <NativeSelectOption key={r} value={r}>
                                  {rangeLabel(r)}
                                </NativeSelectOption>
                              ))}
                            </NativeSelect>
                          )}
                        </FormField>
                        <FormField
                          id={`card-${d.key}-group`}
                          label="Chart by"
                          error={errorFor(failed?.errors, `cards.${i}.group_by`)}
                        >
                          {(control) => (
                            <NativeSelect
                              {...control}
                              value={d.group_by}
                              disabled={!report}
                              onChange={(e) => change(d.key, { group_by: e.target.value })}
                              className="w-full"
                            >
                              <NativeSelectOption value="">No chart</NativeSelectOption>
                              {report?.group_bys.map((g) => (
                                <NativeSelectOption key={g.key} value={g.key}>
                                  {g.label}
                                </NativeSelectOption>
                              ))}
                            </NativeSelect>
                          )}
                        </FormField>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="self-end"
                          aria-label={`Remove card ${i + 1}`}
                          disabled={cards.length === 1}
                          onClick={() => setCards((all) => all.filter((c) => c.key !== d.key))}
                        >
                          <Trash2Icon aria-hidden />
                        </Button>
                      </div>
                    );
                  })}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="self-start"
                    disabled={cards.length >= 24}
                    onClick={() => setCards((all) => [...all, blank(nextKey.current++)])}
                  >
                    <PlusIcon aria-hidden data-icon="inline-start" />
                    Add a card
                  </Button>
                </fieldset>
              </>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" disabled={pending} onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending || !reports}>
                {pending && <Spinner aria-hidden />}
                Make dashboard
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
