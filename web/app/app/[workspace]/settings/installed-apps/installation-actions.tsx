"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { answerRequest, setInstallationStatus, uninstall } from "./actions";

// What owners and admins do with an installed app, from its row: suspend or resume it, and uninstall it, each asked
// first. Once done, focus goes to the list's heading, since the row may have changed or gone.

export function InstallationActions({
  workspaceId,
  installationId,
  name,
  status,
}: {
  workspaceId: string;
  installationId: string;
  name: string;
  status: "active" | "suspended";
}) {
  const focusList = () => document.getElementById("installed")?.focus();
  return (
    <>
      {status === "active" ? (
        <ConfirmButton
          label="Suspend"
          ariaLabel={`Suspend ${name}`}
          destructive={false}
          title={`Suspend ${name}?`}
          description="It stops acting in this workspace at once, and keeps what it was granted: resume it to pick up where it left off."
          confirm="Suspend"
          action={async () => {
            const res = await setInstallationStatus(workspaceId, installationId, "suspended");
            return res.ok ? undefined : res;
          }}
          onConfirmed={() => {
            toast.add({ title: `${name} suspended`, type: "success" });
            focusList();
          }}
        />
      ) : (
        <ConfirmButton
          label="Resume"
          ariaLabel={`Resume ${name}`}
          destructive={false}
          title={`Resume ${name}?`}
          description="It can act in this workspace again, with what it was granted."
          confirm="Resume"
          action={async () => {
            const res = await setInstallationStatus(workspaceId, installationId, "active");
            return res.ok ? undefined : res;
          }}
          onConfirmed={() => {
            toast.add({ title: `${name} resumed`, type: "success" });
            focusList();
          }}
        />
      )}
      <ConfirmButton
        label="Uninstall"
        ariaLabel={`Uninstall ${name}`}
        title={`Uninstall ${name}?`}
        description="It can no longer act in this workspace, and what it was granted is gone. To have it back, install it again."
        confirm="Uninstall"
        action={async () => {
          const res = await uninstall(workspaceId, installationId);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: `${name} uninstalled`, type: "success" });
          focusList();
        }}
      />
    </>
  );
}

// Answering a request: approving installs the app (or upgrades it, to what it asks for now), declining turns it down.
export function RequestActions({
  workspaceId,
  requestId,
  name,
  upgrade,
}: {
  workspaceId: string;
  requestId: string;
  name: string;
  upgrade: boolean;
}) {
  const focusList = () => document.getElementById("requests")?.focus();
  return (
    <>
      <ConfirmButton
        label="Approve"
        ariaLabel={`Approve ${name}`}
        variant="default"
        destructive={false}
        title={upgrade ? `Upgrade ${name}?` : `Install ${name}?`}
        description={
          upgrade
            ? "It gets the version asked for at once, with everything it asks for."
            : "It's installed on this workspace at once, with everything it asks for."
        }
        confirm={upgrade ? "Upgrade" : "Install"}
        action={async () => {
          const res = await answerRequest(workspaceId, requestId, "approved");
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: upgrade ? `${name} upgraded` : `${name} installed`, type: "success" });
          focusList();
        }}
      />
      <ConfirmButton
        label="Decline"
        ariaLabel={`Decline ${name}`}
        title={`Decline ${name}?`}
        description={
          upgrade
            ? "It keeps the version it has, and what it was granted."
            : "It isn't installed. Whoever asked can ask again."
        }
        confirm="Decline"
        action={async () => {
          const res = await answerRequest(workspaceId, requestId, "declined");
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: `${name} declined`, type: "success" });
          focusList();
        }}
      />
    </>
  );
}
