"use client";

import { DownloadIcon } from "lucide-react";
import { useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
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
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import type { Jurisdiction } from "@/lib/application-records";

import { ZoneInput } from "./zone-input";

// Download report: a jurisdiction's records applied over a window of dates, as the CSV the API writes, one row a
// record, the latest of each correction. The form goes to the page's report route, which answers the file to save, so
// the page stays as it is. Its dates start as this quarter so far.
export function ReportDialog({
  slug,
  jurisdictions,
  today,
}: {
  slug: string;
  jurisdictions: Jurisdiction[];
  today: string;
}) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const quarter = `${today.slice(0, 5)}${String(Math.floor((Number(today.slice(5, 7)) - 1) / 3) * 3 + 1).padStart(2, "0")}-01`;
  return (
    <>
      <Button ref={opener} variant="outline" size="sm" onClick={() => setOpen(true)}>
        <DownloadIcon aria-hidden data-icon="inline-start" />
        Download report
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form
            method="get"
            action={`/${slug}/application-records/report`}
            className="flex flex-col gap-4"
            onSubmit={() => setTimeout(() => setOpen(false), 0)}
          >
            <DialogHeader>
              <DialogTitle>Download report</DialogTitle>
              <DialogDescription>
                A jurisdiction&apos;s records applied over the dates you choose, both included, as a CSV file: one row a
                record, the latest of each correction.
              </DialogDescription>
            </DialogHeader>
            <ZoneInput />
            {jurisdictions.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                The workspace has no jurisdictions yet: a report is a jurisdiction&apos;s.
              </p>
            ) : (
              <FormField id="report-jurisdiction" label="Jurisdiction">
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="jurisdiction"
                    required
                    className="w-full"
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  >
                    {jurisdictions.map((j) => (
                      <NativeSelectOption key={j.code} value={j.code}>
                        {j.name} ({j.code})
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                )}
              </FormField>
            )}
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id="report-from" label="From">
                {(control) => <Input {...control} name="from" type="date" required defaultValue={quarter} />}
              </FormField>
              <FormField id="report-until" label="Until">
                {(control) => <Input {...control} name="until" type="date" required defaultValue={today} />}
              </FormField>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                Back
              </Button>
              <Button type="submit" disabled={jurisdictions.length === 0}>
                <DownloadIcon aria-hidden data-icon="inline-start" />
                Download CSV
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
