"use client";

import { ArrowDownWideNarrowIcon } from "lucide-react";
import { useRouter } from "next/navigation";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { toast } from "@harbinger/ui/components/ui/toast";

import { APP_SORTS, type AppSort, appsPage } from "@/lib/authorized-apps";

import { narrowAuthorizedApp, revokeAuthorizedApp, revokeAuthorizedApps } from "./actions";

const revoked = "It stops working at once, everywhere it's signed in, and has to ask you again to act as you.";

// Revoking an app, from its row or its own page (then back to the list). Once it's gone, focus moves to the list's
// heading, since the button that had it went with the row.
export function RevokeApp({ id, name, back = false }: { id: string; name: string; back?: boolean }) {
  const router = useRouter();
  return (
    <ConfirmButton
      label="Revoke"
      ariaLabel={back ? undefined : `Revoke ${name}`}
      title={`Revoke “${name}”?`}
      description={revoked}
      confirm="Revoke access"
      action={async () => {
        const res = await revokeAuthorizedApp(id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `“${name}” revoked`, type: "success" });
        if (back) {
          router.push("/settings/applications");
        } else {
          document.getElementById("applications")?.focus();
        }
      }}
    />
  );
}

// Revoking every app listed at once: for a lost device, or after someone else was signed in as you.
export function RevokeAllApps({ ids }: { ids: string[] }) {
  return (
    <ConfirmButton
      label="Revoke all"
      title={ids.length === 1 ? "Revoke this app?" : `Revoke all ${ids.length} apps?`}
      description="Every app listed here stops working at once, everywhere it's signed in, and has to ask you again to act as you."
      confirm="Revoke all"
      action={async () => {
        const res = await revokeAuthorizedApps(ids);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Every app revoked", type: "success" });
        document.getElementById("applications")?.focus();
      }}
    />
  );
}

// The list's order: a menu of the orders, the one shown checked; choosing one draws the list again in it.
export function SortApps({ sort }: { sort: AppSort }) {
  const router = useRouter();
  const current = APP_SORTS.find((s) => s.value === sort) ?? APP_SORTS[0];
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="sm" />}>
        <ArrowDownWideNarrowIcon aria-hidden data-icon="inline-start" />
        <span>
          <span className="sr-only">Sort: </span>
          {current.label}
        </span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Sort by</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={sort} onValueChange={(value: AppSort) => router.push(appsPage(value))}>
            {APP_SORTS.map((s) => (
              <DropdownMenuRadioItem key={s.value} value={s.value}>
                {s.label}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// Taking one scope or one workspace from an app: it keeps the rest, and the tokens it holds lose it at once. Named by
// the row it's in (titleId). Once it's gone, focus moves to its section's heading (section), since the button that had
// it went with the row.
export function RemoveFromApp({
  id,
  what,
  titleId,
  section,
  keep,
  title,
  description,
}: {
  id: string;
  what: string;
  titleId: string;
  section: string;
  keep: { scopes?: string[]; workspaces?: string[] };
  title: string;
  description: string;
}) {
  const buttonId = `remove-${titleId}`;
  return (
    <ConfirmButton
      label="Remove"
      id={buttonId}
      ariaLabelledBy={`${buttonId} ${titleId}`}
      title={title}
      description={description}
      confirm="Remove"
      action={async () => {
        const res = await narrowAuthorizedApp(id, keep);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `${what} removed`, type: "success" });
        document.getElementById(section)?.focus();
      }}
    />
  );
}
