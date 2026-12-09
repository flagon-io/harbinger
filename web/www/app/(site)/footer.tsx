import Link from "next/link";
import { connection } from "next/server";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";
import { Separator } from "@harbinger/ui/components/ui/separator";

// The site's footer: a little about Harbinger, then the fine print. Before launch, only the fine print's first line:
// every other page redirects home. Rendered per request (Suspense in the layout): one image runs in every environment.
export async function Footer() {
  await connection();
  const year = new Date().getFullYear();
  const copyright = <p>&copy; {year} Flagon, Inc.</p>;
  if (comingSoon(process.env)) {
    return (
      <footer className="border-t">
        <div className="mx-auto max-w-page px-4 py-6 text-sm text-muted-foreground md:px-6">{copyright}</div>
      </footer>
    );
  }
  const { docs } = siteUrls(loadEnvironment(process.env));
  const columns = [
    {
      title: "Product",
      links: [
        { label: "Docs", href: docs },
        { label: "API reference", href: `${docs}/api/reference` },
      ],
    },
    {
      title: "Legal",
      links: [
        { label: "Terms", href: "/terms" },
        { label: "Privacy", href: "/privacy" },
        { label: "Security", href: "/security" },
      ],
    },
  ];
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-page flex-col gap-10 px-4 py-12 md:flex-row md:justify-between md:px-6">
        <div className="flex max-w-xs flex-col gap-2">
          <Link href="/" className="font-display text-xl">
            Harbinger
          </Link>
          <p className="text-sm text-muted-foreground">The platform a business runs on.</p>
        </div>
        <div className="flex gap-16">
          {columns.map((column) => (
            <div key={column.title} className="flex flex-col gap-3 text-sm">
              <p className="font-medium">{column.title}</p>
              {column.links.map((link) => (
                <a key={link.label} href={link.href} className="text-muted-foreground hover:text-foreground">
                  {link.label}
                </a>
              ))}
            </div>
          ))}
        </div>
      </div>
      <Separator />
      <div className="mx-auto flex max-w-page flex-col gap-3 px-4 py-6 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between md:px-6">
        {copyright}
        <nav className="flex flex-wrap gap-x-6 gap-y-2">
          <Link href="/terms" className="hover:text-foreground">
            Terms
          </Link>
          <Link href="/privacy" className="hover:text-foreground">
            Privacy
          </Link>
          <Link href="/security" className="hover:text-foreground">
            Security
          </Link>
        </nav>
      </div>
    </footer>
  );
}
