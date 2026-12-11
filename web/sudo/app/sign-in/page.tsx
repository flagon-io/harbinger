import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { ProductLockup } from "@harbinger/ui/components/product-lockup";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";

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
        <div className="flex justify-center">
          <ProductLockup product="Operators" markColor="var(--mark)" className="text-3xl" />
        </div>
        <Card>
          <CardHeader>
            <CardTitle>
              <h1>Sign in to the console</h1>
            </CardTitle>
            <CardDescription>For this install&apos;s operators, with your passkey or security key.</CardDescription>
          </CardHeader>
          <CardContent>
            <SignInButton addKey={addKey} />
          </CardContent>
        </Card>
        <p className="text-center text-sm text-pretty text-muted-foreground">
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
