import type { Metadata } from "next";
import { connection } from "next/server";
import { Suspense } from "react";

import { siteUrl } from "@harbinger/config";
import { publicPage } from "@harbinger/ui/lib/metadata";

import { SSO_FAILED, SSO_QUERY } from "@/lib/sso";
import { notice } from "@/lib/sso-start";

import { SSOForm } from "./sso-form";

export const metadata: Metadata = publicPage({ title: "Sign in with single sign-on", path: "/sso" });

// /sso: signing in through a workspace's single sign-on, by the address's domain. For anyone, signed in or not: a
// member signed in by password whose workspace requires single sign-on comes here to sign in through it. Sent back
// here when it failed (?sso=failed), it says why: the callback's or a workspace link's words, kept in a cookie for a
// minute (lib/sso.ts), or, with that gone, that it didn't work. The form is drawn at once; the request's parts (the
// site's address for the wordmark, and the notice) come with it, the same form without them until then.
export default function SSOPage({ searchParams }: PageProps<"/sso">) {
  return (
    <Suspense fallback={<SSOForm />}>
      <SSOWithNotice failed={searchParams.then((p) => p[SSO_QUERY] === "failed")} />
    </Suspense>
  );
}

async function SSOWithNotice({ failed }: { failed: Promise<boolean> }) {
  await connection();
  const home = siteUrl(process.env, "www") ?? undefined;
  const message = (await failed) ? ((await notice()) ?? SSO_FAILED) : undefined;
  return <SSOForm home={home} failed={message} />;
}
