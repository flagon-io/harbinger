"use client";

import { useState, useTransition } from "react";

import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { AddressChoice } from "@/lib/notifications";

import type { ActionResult } from "../_settings/action-result";
import { routeWorkspace, setCategoryEmail, setDefaultAddress } from "./actions";

// Each control changes its setting as it's changed, nothing to save: what's chosen shows at once, and goes back, with
// a toast saying why, should the API refuse it.

function useSetting<T>(kept: T, save: (value: T) => Promise<ActionResult>, saved: (value: T) => string) {
  const [value, setValue] = useState(kept);
  const [pending, start] = useTransition();
  const change = (next: T) => {
    setValue(next);
    start(async () => {
      const res = await save(next);
      if (!res.ok) {
        setValue(kept);
        toast.add({ title: "That wasn't changed", description: res.message, type: "error" });
        return;
      }
      toast.add({ title: saved(next), type: "success" });
    });
  };
  return { value, pending, change };
}

/** Your default address: your primary (whichever it is), or another verified one. */
export function DefaultAddress({ chosen, choices }: { chosen: string | null; choices: AddressChoice[] }) {
  const { value, pending, change } = useSetting(
    chosen ?? "",
    (id) => setDefaultAddress(id || null),
    () => "Default address saved",
  );
  return (
    <AddressSelect
      id="default-address"
      label="Default address for notifications"
      value={value}
      pending={pending}
      onChange={change}
      fallback={`Your primary address${primaryOf(choices)}`}
      choices={choices.filter((c) => !c.is_primary)}
    />
  );
}

/** Where one workspace's notifications go: your default, or another verified address. */
export function WorkspaceAddress({
  workspaceId,
  workspaceName,
  chosen,
  choices,
}: {
  workspaceId: string;
  workspaceName: string;
  chosen: string | null;
  choices: AddressChoice[];
}) {
  const { value, pending, change } = useSetting(
    chosen ?? "",
    (id) => routeWorkspace(workspaceId, id || null),
    () => `${workspaceName}'s notifications saved`,
  );
  return (
    <AddressSelect
      id={`route-${workspaceId}`}
      label={`Address for ${workspaceName}'s notifications`}
      value={value}
      pending={pending}
      onChange={change}
      fallback="Your default address"
      choices={choices}
    />
  );
}

function AddressSelect({
  id,
  label,
  value,
  pending,
  onChange,
  fallback,
  choices,
}: {
  id: string;
  label: string;
  value: string;
  pending: boolean;
  onChange: (value: string) => void;
  fallback: string;
  choices: AddressChoice[];
}) {
  return (
    <NativeSelect
      id={id}
      aria-label={label}
      size="sm"
      className="w-full sm:w-72"
      value={value}
      aria-busy={pending || undefined}
      onChange={(e) => onChange(e.target.value)}
    >
      <NativeSelectOption value="">{fallback}</NativeSelectOption>
      {choices.map((c) => (
        <NativeSelectOption key={c.id} value={c.id}>
          {c.email}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  );
}

function primaryOf(choices: AddressChoice[]): string {
  const primary = choices.find((c) => c.is_primary);
  return primary ? ` (${primary.email})` : "";
}

/** Whether a category reaches you by email: on or off, or always on, where it can't be turned off. */
export function CategoryEmail({
  categoryId,
  name,
  enabled,
  required,
}: {
  categoryId: string;
  name: string;
  enabled: boolean;
  required: boolean;
}) {
  const { value, change } = useSetting(
    enabled,
    (on) => setCategoryEmail(categoryId, on),
    (on) => `${name} by email turned ${on ? "on" : "off"}`,
  );
  return (
    <Switch
      aria-label={`Email me ${name.toLowerCase()}`}
      checked={required || value}
      disabled={required}
      onCheckedChange={(on) => change(on)}
    />
  );
}
