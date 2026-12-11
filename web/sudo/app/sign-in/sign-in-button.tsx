"use client";

import { FingerprintIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { getPasskey, passkeyError, passkeysSupported } from "@harbinger/config/webauthn";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { tapHeight } from "@harbinger/ui/lib/tap";

import type { ActionResult } from "@/lib/action-result";

import { finishSignIn, startSignIn } from "../actions";

// Signing in: a challenge from the API for any of this install's keys (a discoverable sign-in: no address asked, so
// nothing says whose account exists), the browser's own prompt, then the key's answer back to the API, which starts
// the operator session. What went wrong says so, and a key that isn't an operator's points to where one is added.
export function SignInButton({ addKey }: { addKey: string }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();

  async function signIn() {
    setPending(true);
    setFailed(undefined);
    const res = await attempt();
    if (res.ok) {
      router.replace("/");
      router.refresh();
      return;
    }
    setPending(false);
    setFailed(res);
  }

  async function attempt(): Promise<ActionResult> {
    if (!passkeysSupported()) {
      return { ok: false, message: "This browser can't use passkeys. Try another browser or device." };
    }
    const started = await startSignIn();
    if (!started.ok) {
      return started;
    }
    let credential: Record<string, unknown>;
    try {
      credential = await getPasskey(started.options);
    } catch (error) {
      return { ok: false, message: passkeyError(error) };
    }
    return finishSignIn(started.id, credential);
  }

  return (
    <div className="flex flex-col gap-4">
      {failed && (
        <Alert variant="destructive">
          <AlertTitle>You&apos;re not signed in</AlertTitle>
          <AlertDescription>
            <p>{failed.message}</p>
            <p>
              Only an operator&apos;s passkey signs in here.{" "}
              <a href={addKey} className="underline underline-offset-4">
                Add one in your account&apos;s security settings
              </a>
              .
            </p>
            {failed.requestId && (
              <p className="text-xs">
                Request ID: <code className="font-mono">{failed.requestId}</code>
              </p>
            )}
          </AlertDescription>
        </Alert>
      )}
      <Button type="button" className={tapHeight} onClick={signIn} disabled={pending}>
        {pending ? <Spinner aria-hidden /> : <FingerprintIcon aria-hidden data-icon="inline-start" />}
        Sign in with a passkey
      </Button>
    </div>
  );
}
