"use client";

import { KeyRoundIcon, UserIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import type { SSOConnection } from "@/lib/api";

import { makeRecoveryCodes, setRequired } from "./actions";
import { RecoveryCodesDialog } from "./recovery-codes-dialog";
import { requireSection } from "./sso-header";

// Requiring single sign-on of every member: only once an owner has tested it, its consequence said beside it, and the
// members it would shut out until they sign in through it listed by name before it's turned on. Requiring it (and
// making new recovery codes) needs a recent sign-in; it answers the owner's recovery codes, shown once, after which the
// page is drawn again, which may be to say the workspace now wants them to sign in through it too.
export function SSORequirement({
  workspace,
  connection: c,
  notSignedIn,
  manage,
}: {
  workspace: { id: string; slug: string; name: string };
  connection: SSOConnection;
  /** the members who haven't signed in through it yet, by name */
  notSignedIn: readonly { id: string; name: string }[];
  manage: boolean;
}) {
  const router = useRouter();
  const withStepUp = useStepUp();
  const [want, setWant] = useState(c.required);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<{ title: string; res: ActionResult & { ok: false } }>();
  const [codes, setCodes] = useState<string[]>();
  const tested = c.tested_at !== null;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setFailed(undefined);
    const res = await withStepUp(() => setRequired(workspace.id, want));
    setPending(false);
    if (!res.ok) {
      setFailed({ title: "The requirement wasn't changed", res });
      return;
    }
    toast.add({
      title: want ? "Single sign-on is required" : "Single sign-on is no longer required",
      type: "success",
    });
    if (res.recoveryCodes) {
      setCodes(res.recoveryCodes);
    } else {
      router.refresh();
    }
  }

  async function newCodes() {
    setPending(true);
    setFailed(undefined);
    const res = await withStepUp(() => makeRecoveryCodes(workspace.id));
    setPending(false);
    if (!res.ok) {
      setFailed({ title: "New codes weren't made", res });
      return;
    }
    setCodes(res.codes);
  }

  return (
    <SettingsSection {...requireSection}>
      <FailedAlert title={failed?.title ?? ""} message={failed?.res.message} requestId={failed?.res.requestId} />
      <form onSubmit={submit} className="flex flex-col gap-6">
        <Field orientation="horizontal" data-disabled={!manage || (!tested && !c.required) || undefined}>
          <Checkbox
            id="sso-required"
            name="required"
            checked={want}
            disabled={!manage || (!tested && !c.required) || pending}
            onCheckedChange={(on) => setWant(on)}
          />
          <FieldContent>
            <FieldLabel htmlFor="sso-required">Require single sign-on for all members</FieldLabel>
            <FieldDescription>
              Members who haven&apos;t signed in through it can&apos;t reach the workspace until they do, you included,
              and anyone&apos;s tokens stop working there until their person has. Owners get recovery codes, should your
              identity provider fail.
              {!tested && !c.required && " Test it first: only a tested connection can be required."}
            </FieldDescription>
          </FieldContent>
        </Field>
        {manage && (
          <div className="flex justify-end">
            <Button type="submit" disabled={pending || want === c.required}>
              {pending && <Spinner aria-hidden />}
              Save
            </Button>
          </div>
        )}
      </form>
      {notSignedIn.length > 0 ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">
            {c.required
              ? "These members haven't signed in through it yet, and can't reach the workspace until they do:"
              : "These members haven't signed in through it yet: required, they'd lose access to the workspace until they do."}
          </p>
          <SettingsList label="Members who haven't signed in through single sign-on">
            {notSignedIn.map((m) => (
              <ListRow key={m.id} icon={<UserIcon />} title={m.name} description="Not signed in through it yet" />
            ))}
          </SettingsList>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">Every member has signed in through it.</p>
      )}
      {manage && c.required && (
        <SettingsList label="Your recovery codes">
          <ListRow
            icon={<KeyRoundIcon />}
            title={<span id="sso-recovery-codes">Your recovery codes</span>}
            description={`${c.recovery_codes_left === 1 ? "1 left" : `${c.recovery_codes_left} left`}. Each lets you in for an hour should your identity provider fail; new ones replace them.`}
            actions={
              <Button
                variant="outline"
                size="sm"
                id="sso-new-codes"
                aria-labelledby="sso-new-codes sso-recovery-codes"
                disabled={pending}
                onClick={newCodes}
              >
                Make new codes
              </Button>
            }
          />
        </SettingsList>
      )}
      <RecoveryCodesDialog
        workspace={workspace}
        codes={codes}
        onDone={() => {
          setCodes(undefined);
          router.refresh();
        }}
      />
    </SettingsSection>
  );
}
