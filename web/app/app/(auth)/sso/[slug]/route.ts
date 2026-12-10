import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { isSlug, SSO_QUERY } from "@/lib/sso";
import { keepNotice, startSSO } from "@/lib/sso-start";

const noSSO = "There's no single sign-on at that address: sign in with your address instead.";

// A workspace's own sign-in link, /sso/<slug>: starts its single sign-on at once (POST /sso-sign-ins by its slug) and
// sends the browser to its identity provider. A navigation, never a form, so the redirect to another origin isn't a
// form's, which form-action 'self' would block. With no single sign-on there, or the provider not answering, it's
// /sso that says so, where an address can be tried instead.
export async function GET(_request: NextRequest, ctx: RouteContext<"/sso/[slug]">) {
  const { slug } = await ctx.params;
  if (!isSlug(slug)) {
    await keepNotice(noSSO);
    redirect(`/sso?${SSO_QUERY}=failed`);
  }
  const res = await startSSO({ workspace_slug: slug });
  if (res.ok) {
    redirect(res.data);
  }
  await keepNotice(res.error.message);
  redirect(`/sso?${SSO_QUERY}=failed`);
}
