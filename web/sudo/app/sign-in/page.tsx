import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { ProductLockup } from "@harbinger/ui/components/product-lockup";

import { api, sessionToken } from "@/lib/api";
import { addPasskeyUrl } from "@/lib/session";
import type { OperatorSession } from "@/lib/types";

import { SignInButton } from "./sign-in-button";

export const metadata: Metadata = { title: "Sign in" };

// The console's sign-in: a passkey or a security key alone, never a password or a code
// (docs/engineering/operators.md#signing-in). The browser offers whichever of the operator's keys is for this install,
// so nothing is typed and no address is asked for. Someone already signed in goes to the search. A key is added in the
// app's own security settings, where the person's account is: the one they add there is the one that signs in here.
export default async function SignInPage() {
  await connection();
  if (await sessionToken()) {
    const res = await api<OperatorSession>("GET", "/operator-sessions/current");
    if (res.ok) {
      redirect("/");
    }
  }
  const addKey = addPasskeyUrl(siteUrl(process.env, "app"));
  return (
    <main id="content" className="flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex flex-col items-center gap-6 text-center">
          <ProductLockup product="Operators" markColor="var(--mark)" className="text-3xl" />
          <div className="flex flex-col gap-2">
            <h1 className="font-semibold tracking-tight text-2xl">Sign in to the console</h1>
            <p className="text-sm text-balance text-muted-foreground">
              For this install&apos;s operators, with your passkey or security key.
            </p>
          </div>
        </div>
        <div className="rounded-xl border p-5 sm:p-6">
          <SignInButton addKey={addKey} />
        </div>
        <p className="rounded-xl border p-4 text-center text-sm text-pretty text-muted-foreground">
          No passkey yet?{" "}
          <a href={addKey} className="text-primary underline-offset-4 hover:underline">
            Add one in your account&apos;s security settings
          </a>
          , then come back.
        </p>
      </div>
    </main>
  );
}
