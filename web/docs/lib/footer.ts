import { policyUrl, siteUrl } from "@harbinger/config";

import { urls } from "./site.ts";

/**
 * The docs' footer: home is the install's site, or with none, the app; and the fine print is the install's policies,
 * each left out where it has none.
 */
export function footer(env: Record<string, string | undefined>) {
  const links = [
    { label: "Terms", href: policyUrl(env, "terms") },
    { label: "Privacy", href: policyUrl(env, "privacy") },
    { label: "Security", href: policyUrl(env, "security") },
  ];
  return {
    home: siteUrl(env, "www") ?? urls(env).app,
    links: links.filter((link): link is { label: string; href: string } => link.href !== null),
  };
}
