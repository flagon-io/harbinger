import { brandIcon } from "@harbinger/ui/components/brand-icon";

// The manifest's icons (manifest.ts): the 192 and 512 pixel ones installing the site needs, and a maskable 512.
const icons: Record<string, () => Response> = {
  "192.png": () => brandIcon(192),
  "512.png": () => brandIcon(512),
  "maskable-512.png": () => brandIcon(512, "maskable"),
};

export async function GET(_request: Request, { params }: RouteContext<"/icons/[icon]">) {
  const icon = icons[(await params).icon];
  return icon ? icon() : new Response("Not found", { status: 404 });
}
