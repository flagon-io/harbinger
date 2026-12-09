import { urls } from "@/lib/site";

// The site's footer: the way back to Harbinger's site beside the copyright, and the fine print, as at the foot of www,
// whose pages it links to in this environment. The way back sits on the left, so the fine print keeps its place on the
// right. The docs are for reading, so there's nothing else here to wander off to.
export function Footer() {
  const { www } = urls();
  const links = [
    { label: "Terms", href: `${www}/terms` },
    { label: "Privacy", href: `${www}/privacy` },
    { label: "Security", href: `${www}/security` },
  ];
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-page flex-col gap-3 px-4 py-6 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between md:px-6">
        <p className="flex flex-wrap gap-x-6 gap-y-2">
          <a href={www} className="hover:text-foreground">
            Harbinger
          </a>
          <span>&copy; {new Date().getFullYear()} Flagon, Inc.</span>
        </p>
        <nav aria-label="Fine print" className="flex flex-wrap gap-x-6 gap-y-2">
          {links.map((link) => (
            <a key={link.label} href={link.href} className="hover:text-foreground">
              {link.label}
            </a>
          ))}
        </nav>
      </div>
    </footer>
  );
}
