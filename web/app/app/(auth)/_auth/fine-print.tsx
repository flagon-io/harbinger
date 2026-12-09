import { connection } from "next/server";

import { loadEnvironment, siteUrls } from "@harbinger/config";

// Each link's hit area reaches past its words, to a finger's 44 pixels, without moving them.
const linkClass = "relative after:absolute after:-inset-x-3 after:-inset-y-3.5 hover:text-foreground hover:underline";

// The links at the foot of the sign-in pages: the policies, on www, and the docs, each in this environment. Rendered
// per request (Suspense in the layout), never at build, where there's no environment: one image runs in every
// environment.
export async function FinePrint() {
  await connection();
  const { www, docs } = siteUrls(loadEnvironment(process.env));
  return <FinePrintLinks www={www} docs={docs} />;
}

/** The links themselves; until the sites' addresses are known (Suspense's fallback), each is its word alone. */
export function FinePrintLinks({ www, docs }: { www?: string; docs?: string }) {
  return (
    <nav className="flex flex-wrap justify-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
      {[
        { label: "Terms", href: www && `${www}/terms` },
        { label: "Privacy", href: www && `${www}/privacy` },
        { label: "Security", href: www && `${www}/security` },
        { label: "Docs", href: docs },
      ].map((link) =>
        link.href ? (
          <a key={link.label} href={link.href} className={linkClass}>
            {link.label}
          </a>
        ) : (
          <span key={link.label}>{link.label}</span>
        ),
      )}
    </nav>
  );
}
