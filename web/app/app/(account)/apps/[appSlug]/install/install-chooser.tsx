"use client";

import { CheckIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldDescription, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { managesApps } from "@/lib/apps";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import { roleLabel } from "@/lib/workspaces";

import { askForApp, type InstallResult, installApp } from "./actions";

type Choice = { id: string; slug: string; name: string; role: string };

/**
 * Choosing the workspace to install an app on: any of yours, those you own or administer to install it on at once,
 * the others to ask their owners and admins. A conflict (installed there already, or a newer version published since
 * the page was drawn) says so, with the way to see it again.
 */
export function InstallChooser({
  app,
  workspaces,
}: {
  app: { id: string; name: string; versionId: string };
  workspaces: readonly Choice[];
}) {
  const router = useRouter();
  const [stamp, renew] = useIdempotencyKey();
  const [chosen, setChosen] = useState(workspaces.find((w) => managesApps(w.role))?.id ?? workspaces[0]?.id ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<InstallResult & { asked?: string }>();
  const failed = result && !result.ok ? result : undefined;
  const workspace = workspaces.find((w) => w.id === chosen);
  const installs = workspace !== undefined && managesApps(workspace.role);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!workspace) {
      return;
    }
    const data = new FormData();
    data.set("workspace_id", workspace.id);
    data.set("workspace_slug", workspace.slug);
    data.set("app_id", app.id);
    data.set("app_version_id", app.versionId);
    stamp(data);
    setPending(true);
    const res = installs ? await installApp(data) : await askForApp(data);
    setPending(false);
    setResult(res.ok && !installs ? { ...res, asked: workspace.name } : res);
  }

  if (result?.ok && result.asked) {
    return (
      <Alert>
        <CheckIcon aria-hidden />
        <AlertTitle>Asked</AlertTitle>
        <AlertDescription>
          {result.asked}&apos;s owners and admins can see your request with its installed apps, to install {app.name} or
          decline.
        </AlertDescription>
      </Alert>
    );
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <FieldSet>
        <FieldLegend variant="label">Install it on</FieldLegend>
        <FieldDescription>
          You install it on a workspace you own or administer; on another, you ask its owners and admins.
        </FieldDescription>
        <RadioGroup
          aria-label="Workspace"
          value={chosen}
          onValueChange={(value) => {
            setChosen(String(value));
            setResult(undefined);
            renew();
          }}
          className="flex flex-col gap-2"
        >
          {workspaces.map((w) => (
            <FieldLabel
              key={w.id}
              htmlFor={`workspace-${w.id}`}
              className="flex cursor-pointer items-center gap-3 rounded-lg border p-3 font-normal has-data-checked:border-primary"
            >
              <RadioGroupItem id={`workspace-${w.id}`} value={w.id} />
              <WorkspaceMark name={w.name} />
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-sm font-medium">{w.name}</span>
                <span className="text-xs text-muted-foreground">
                  {roleLabel(w.role)}
                  {managesApps(w.role) ? "" : ": you'd ask an admin"}
                </span>
              </span>
            </FieldLabel>
          ))}
        </RadioGroup>
      </FieldSet>
      <FailedAlert
        title={installs ? "It wasn't installed" : "Nobody was asked"}
        message={failed?.message}
        requestId={failed?.requestId}
      />
      {failed?.conflict && (
        <Button type="button" variant="outline" onClick={() => router.refresh()}>
          See it again
        </Button>
      )}
      <Button type="submit" disabled={pending || !workspace}>
        {pending && <Spinner aria-hidden />}
        {workspace ? (installs ? `Install on ${workspace.name}` : `Ask an admin of ${workspace.name}`) : "Install"}
      </Button>
    </form>
  );
}
