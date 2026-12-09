import Link from "next/link";
import { connection } from "next/server";

import { loadEnvironment, siteUrls } from "@harbinger/config";

// Each link's hit area reaches past its words, to a finger's 44 pixels, without moving them.
const linkClass = "relative after:absolute after:-inset-x-3 after:-inset-y-3.5 hover:text-foreground hover:underline";

// The links at the foot of the sign-in pages: the policies, and the docs in this environment. Rendered per request
// (Suspense in the layout), never at build, where there's no environment: one image runs in every environment.
export async function FinePrint() {
  await connection();
  return <FinePrintLinks docs={siteUrls(loadEnvironment(process.env)).docs} />;
}

/** The links themselves; until the docs' address is known (Suspense's fallback), Docs is its word alone. */
export function FinePrintLinks({ docs }: { docs?: string }) {
  return (
    <nav className="flex flex-wrap justify-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
      {[
        { label: "Terms", href: "/terms" },
        { label: "Privacy", href: "/privacy" },
        { label: "Security", href: "/security" },
      ].map((link) => (
        <Link key={link.href} href={link.href} className={linkClass}>
          {link.label}
        </Link>
      ))}
      {docs ? (
        <a href={docs} className={linkClass}>
          Docs
        </a>
      ) : (
        <span>Docs</span>
      )}
    </nav>
  );
}
