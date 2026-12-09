import { ScrollPanel } from "@harbinger/ui/components/scroll-panel";

const pages = Array.from({ length: 30 }, (_, i) => ({ name: `Page ${i + 1}`, href: `#page-${i + 1}` }));

// A sidebar's list, as tall as it needs up to its cap, then scrolling on its own.
export default function ScrollPanelDemo() {
  return (
    <ScrollPanel className="max-h-72 w-56 rounded-md border">
      <nav aria-label="A project's pages" className="p-2 text-sm">
        <ul className="flex flex-col gap-0.5">
          {pages.map((page) => (
            <li key={page.href}>
              <a
                href={page.href}
                className="flex h-9 items-center rounded-lg px-3 text-muted-foreground hover:text-foreground"
              >
                {page.name}
              </a>
            </li>
          ))}
        </ul>
      </nav>
    </ScrollPanel>
  );
}
