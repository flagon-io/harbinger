import { connection } from "next/server";

import { policyUrl, siteUrl } from "@harbinger/config";

// Each link's hit area reaches past its words, to a finger's 44 pixels, without moving them.
const linkClass = "relative after:absolute after:-inset-x-3 after:-inset-y-3.5 hover:text-foreground hover:underline";

// The links at the foot of the sign-in pages: the install's policies and its docs, each left out where it has none.
// Rendered per request (Suspense in the layout), never at build, where there's no environment: one image runs in every
// install.
export async function FinePrint() {
  await connection();
  return (
    <FinePrintLinks
      links={[
        { label: "Terms", href: policyUrl(process.env, "terms") },
        { label: "Privacy", href: policyUrl(process.env, "privacy") },
        { label: "Security", href: policyUrl(process.env, "security") },
        { label: "Docs", href: siteUrl(process.env, "docs") },
      ]}
    />
  );
}

/**
 * The links themselves. Until the install's addresses are known (Suspense's fallback), there are none, in a line of
 * their height, so the page doesn't move when they come.
 */
export function FinePrintLinks({ links = [] }: { links?: { label: string; href: string | null }[] }) {
  return (
    <nav className="flex min-h-4 flex-wrap justify-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
      {links.map((link) =>
        link.href ? (
          <a key={link.label} href={link.href} className={linkClass}>
            {link.label}
          </a>
        ) : null,
      )}
    </nav>
  );
}
