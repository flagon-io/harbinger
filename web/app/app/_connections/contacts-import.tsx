"use client";

import { DownloadIcon, EyeIcon } from "lucide-react";
import { useState } from "react";

import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { Announce } from "@/app/[workspace]/settings/_settings/connection-steps";
import type { Connection, ContactImport } from "@/lib/connections";

import { importContacts } from "./actions";

// Importing a contacts connection's contacts, previewed first: what it read, what it'd import and what it'd skip and
// why, the first 25 as they'd be imported, then the import itself, written through Contacts where it's available in
// the workspace. Test data is marked as such.
export function ContactsImport({
  workspaceId,
  connection: c,
  titleId,
}: {
  workspaceId: string;
  connection: Connection;
  titleId: string;
}) {
  const [pending, setPending] = useState<"preview" | "import">();
  const [preview, setPreview] = useState<ContactImport>();
  const [done, setDone] = useState<ContactImport>();
  const [failed, setFailed] = useState<{ message: string; requestId?: string }>();
  const run = async (dryRun: boolean) => {
    setPending(dryRun ? "preview" : "import");
    setFailed(undefined);
    const res = await importContacts(workspaceId, c.id, dryRun, crypto.randomUUID());
    setPending(undefined);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    if (dryRun) {
      setPreview(res.result);
      setDone(undefined);
    } else {
      setDone(res.result);
      setPreview(undefined);
    }
  };
  return (
    <div className="mt-2 flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          id={`preview-${c.id}`}
          aria-labelledby={`preview-${c.id} ${titleId}`}
          disabled={pending !== undefined || c.health === "reconnect"}
          onClick={() => run(true)}
        >
          {pending === "preview" ? <Spinner aria-hidden /> : <EyeIcon aria-hidden data-icon="inline-start" />}
          Preview import
        </Button>
        {preview?.available && preview.importable > 0 && (
          <Button
            size="sm"
            id={`import-${c.id}`}
            aria-labelledby={`import-${c.id} ${titleId}`}
            disabled={pending !== undefined}
            onClick={() => run(false)}
          >
            {pending === "import" ? <Spinner aria-hidden /> : <DownloadIcon aria-hidden data-icon="inline-start" />}
            Import {preview.importable} {preview.importable === 1 ? "contact" : "contacts"}
          </Button>
        )}
      </div>
      <FailedAlert title="The contacts weren't read" message={failed?.message} requestId={failed?.requestId} />
      {preview && <Preview result={preview} label={`${c.connector_name}'s contacts, as they'd be imported`} />}
      {done && (
        <Card size="sm">
          <CardHeader>
            <CardTitle>{done.message}</CardTitle>
            <CardAction className="flex flex-wrap gap-2">
              <StatusBadge tone="live">Imported</StatusBadge>
              {done.test && <StatusBadge tone="pending">Test data</StatusBadge>}
            </CardAction>
          </CardHeader>
          <Announce text={done.message} />
        </Card>
      )}
    </div>
  );
}

function Preview({ result: r, label }: { result: ContactImport; label: string }) {
  const facts = [
    { term: "Read", value: r.read },
    { term: "Ready to import", value: r.importable },
    { term: "Skipped: no name or address", value: r.skipped_empty },
    { term: "Skipped: address already listed", value: r.skipped_duplicates },
  ];
  return (
    <Card size="sm">
      <CardHeader>
        <CardTitle>{r.message}</CardTitle>
        {!r.available && (
          <CardDescription>
            Contacts isn&apos;t available in this workspace yet, so nothing can be imported: this preview shows what
            would be.
          </CardDescription>
        )}
        <CardAction className="flex flex-wrap gap-2">
          <StatusBadge tone="pending">Preview</StatusBadge>
          {r.test && <StatusBadge tone="pending">Test data</StatusBadge>}
        </CardAction>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
          {facts.map((f) => (
            <div key={f.term} className="contents">
              <dt className="text-muted-foreground">{f.term}</dt>
              <dd className="tabular-nums">{f.value}</dd>
            </div>
          ))}
        </dl>
        {r.sample.length > 0 && (
          <Table aria-label={label}>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Email</TableHead>
                <TableHead>Phone</TableHead>
                <TableHead>Company</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {r.sample.map((s, i) => (
                <TableRow key={`${s.email}-${i}`}>
                  <TableCell>{s.name || "—"}</TableCell>
                  <TableCell>{s.email || "—"}</TableCell>
                  <TableCell>{s.phone || "—"}</TableCell>
                  <TableCell>{s.company || "—"}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        <Announce text={r.message} />
      </CardContent>
    </Card>
  );
}
