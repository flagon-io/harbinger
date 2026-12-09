"use client";

import { CheckIcon, LaptopIcon } from "lucide-react";
import { useId } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";

import { type ConsentClient, type ListedScope, clientHosts, clientInitials } from "@/lib/consent";

// What the consent page is made of (consent.tsx): the app as it's named, the warning about apps on the device, the
// scopes, and the workspaces to tick.

export type Workspace = { id: string; name: string };

// The app: its initials in place of a logo (none is fetched), its name, and the hostnames it's known by, which are
// what can be trusted. Its name is its own claim.
export function ClientIdentity({ client }: { client: ConsentClient }) {
  const { host, redirectHost } = clientHosts(client);
  return (
    <div className="flex items-start gap-4">
      <span
        aria-hidden
        className="flex size-12 shrink-0 items-center justify-center rounded-xl border bg-muted text-lg font-medium"
      >
        {clientInitials(client.name)}
      </span>
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium wrap-break-word">{client.name}</span>
          {client.verified ? (
            <Badge variant="secondary">
              <CheckIcon aria-hidden />
              Verified
            </Badge>
          ) : (
            <Badge variant="outline">Unverified</Badge>
          )}
        </div>
        {host && (
          <p className="text-sm break-all text-muted-foreground">
            From <span className="font-mono text-foreground">{host}</span>
          </p>
        )}
        {redirectHost && (
          <p className="text-sm break-all text-muted-foreground">
            Sends you back to <span className="font-mono text-foreground">{redirectHost}</span>
          </p>
        )}
        {!client.verified && (
          <p className="text-sm text-muted-foreground">
            Harbinger hasn&apos;t verified who makes this app. Its name is what it says about itself.
          </p>
        )}
      </div>
    </div>
  );
}

// What could be posing as the app: anything on the device, when it only ever comes back to this computer.
export function ClientWarning({ client }: { client: ConsentClient }) {
  if (!client.loopback_only) {
    return null;
  }
  return (
    <Alert>
      <LaptopIcon aria-hidden />
      <AlertTitle>Only approve an app you just started</AlertTitle>
      <AlertDescription>
        This app runs on your computer, and any app on it could use this name. Approve only if you started connecting it
        yourself, just now.
      </AlertDescription>
    </Alert>
  );
}

// The scopes, from the catalog, those acting on the person apart from those acting in the workspaces picked. Phase 1
// grants all of them or none, so there's nothing to untick.
export function ScopeList({
  title,
  scopes,
  quiet = false,
}: {
  title: string;
  scopes: readonly ListedScope[];
  /** what the grant holds already: said, but not what's being asked */
  quiet?: boolean;
}) {
  const groups = [
    { label: "As you", scopes: scopes.filter((s) => s.level === "user") },
    { label: "In the workspaces you choose", scopes: scopes.filter((s) => s.level === "workspace") },
  ].filter((g) => g.scopes.length > 0);
  return (
    <section className="flex flex-col gap-3" aria-label={title}>
      <h2 className="text-sm font-medium">{title}</h2>
      <div className="flex flex-col divide-y rounded-lg border">
        {groups.map((g) => (
          <div key={g.label} className="flex flex-col gap-3 p-4">
            <p className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{g.label}</p>
            <ul className="flex flex-col gap-3">
              {g.scopes.map((s) => (
                <li key={s.name} className="flex gap-3">
                  <CheckIcon
                    aria-hidden
                    className={quiet ? "mt-0.5 size-4 shrink-0 text-muted-foreground" : "mt-0.5 size-4 shrink-0"}
                  />
                  <span className="flex min-w-0 flex-col gap-0.5">
                    <span className={quiet ? "text-sm text-muted-foreground" : "text-sm"}>
                      {s.description || s.name}
                    </span>
                    <code className="font-mono text-xs text-muted-foreground">{s.name}</code>
                  </span>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}

// The workspaces to tick, none ticked to begin with, and every one of theirs, now and later, below: ticking that
// ticks them all.
export function WorkspacePicker({
  offered,
  fresh,
  all,
  picked,
  invalid,
  disabled,
  onAll,
  onPick,
}: {
  offered: readonly Workspace[];
  /** no grant yet: offered is every workspace of theirs */
  fresh: boolean;
  all: boolean;
  picked: readonly string[];
  invalid: boolean;
  disabled: boolean;
  onAll: (on: boolean) => void;
  onPick: (id: string, on: boolean) => void;
}) {
  const id = useId();
  return (
    <div className="flex flex-col divide-y rounded-lg border">
      {offered.length === 0 && (
        <p className="p-4 text-sm text-muted-foreground">
          {fresh
            ? "You're not in any workspace yet. You can let it reach the ones you join later."
            : "There are no other workspaces of yours to add. You can still let it reach the ones you join later."}
        </p>
      )}
      {offered.map((w) => (
        <Field key={w.id} orientation="horizontal" className="px-4 py-3">
          <Checkbox
            id={`${id}-${w.id}`}
            checked={all || picked.includes(w.id)}
            disabled={all || disabled}
            aria-invalid={invalid || undefined}
            onCheckedChange={(on) => onPick(w.id, on)}
          />
          <FieldLabel htmlFor={`${id}-${w.id}`} className="font-normal">
            {w.name}
          </FieldLabel>
        </Field>
      ))}
      <Field orientation="horizontal" className="px-4 py-3">
        <Checkbox
          id={`${id}-all`}
          checked={all}
          disabled={disabled}
          aria-invalid={invalid || undefined}
          aria-describedby={`${id}-all-description`}
          onCheckedChange={(on) => onAll(on)}
        />
        <div className="flex flex-col gap-0.5">
          <FieldLabel htmlFor={`${id}-all`} className="font-normal">
            All my workspaces, including ones I join later
          </FieldLabel>
          <FieldDescription id={`${id}-all-description`}>
            You may be asked to confirm it&apos;s you first.
          </FieldDescription>
        </div>
      </Field>
    </div>
  );
}
