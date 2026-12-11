"use client";

import { CheckIcon, LaptopIcon } from "lucide-react";
import { useId } from "react";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from "@harbinger/ui/components/ui/field";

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
      <Avatar size="lg" aria-hidden>
        <AvatarFallback>{clientInitials(client.name)}</AvatarFallback>
      </Avatar>
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium wrap-break-word">{client.name}</span>
          {client.verified ? (
            <StatusBadge tone="settled">
              <CheckIcon aria-hidden />
              Verified
            </StatusBadge>
          ) : (
            <StatusBadge tone="pending">Unverified</StatusBadge>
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

// The scopes, from the catalog, those acting on the person apart from those acting in the workspaces picked: a list
// for each. Phase 1 grants all of them or none, so there's nothing to untick.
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
      {groups.map((g) => (
        <div key={g.label} className="flex flex-col gap-2">
          <h3 className="text-sm text-muted-foreground">{g.label}</h3>
          <SettingsList label={g.label}>
            {g.scopes.map((s) => (
              <ListRow
                key={s.name}
                icon={<CheckIcon aria-hidden />}
                title={
                  quiet ? (
                    <span className="text-muted-foreground">{s.description || s.name}</span>
                  ) : (
                    s.description || s.name
                  )
                }
                description={<code className="font-mono text-xs">{s.name}</code>}
              />
            ))}
          </SettingsList>
        </div>
      ))}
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
    <FieldGroup className="gap-3">
      {offered.length === 0 && (
        <FieldDescription>
          {fresh
            ? "You're not in any workspace yet. You can let it reach the ones you join later."
            : "There are no other workspaces of yours to add. You can still let it reach the ones you join later."}
        </FieldDescription>
      )}
      {offered.map((w) => (
        <Field key={w.id} orientation="horizontal">
          <Checkbox
            id={`${id}-${w.id}`}
            checked={all || picked.includes(w.id)}
            disabled={all || disabled}
            aria-invalid={invalid || undefined}
            onCheckedChange={(on) => onPick(w.id, on)}
          />
          <FieldLabel htmlFor={`${id}-${w.id}`}>{w.name}</FieldLabel>
        </Field>
      ))}
      <Field orientation="horizontal">
        <Checkbox
          id={`${id}-all`}
          checked={all}
          disabled={disabled}
          aria-invalid={invalid || undefined}
          aria-describedby={`${id}-all-description`}
          onCheckedChange={(on) => onAll(on)}
        />
        <FieldContent>
          <FieldLabel htmlFor={`${id}-all`}>All my workspaces, including ones I join later</FieldLabel>
          <FieldDescription id={`${id}-all-description`}>
            You may be asked to confirm it&apos;s you first.
          </FieldDescription>
        </FieldContent>
      </Field>
    </FieldGroup>
  );
}
