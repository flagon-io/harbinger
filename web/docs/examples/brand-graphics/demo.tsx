import { ModuleCorners, Signal } from "@harbinger/ui/components/brand-graphics";

// A hero in small: the modules in its corners, their lines of fact between the bottom two, and the signal behind.
export default function BrandGraphicsDemo() {
  return (
    <div className="relative isolate flex h-80 w-full items-center overflow-clip rounded-lg border bg-background p-12">
      <ModuleCorners start="staging · iad" end="MIT · ©2026 Flagon, Inc." />
      <Signal className="absolute top-1/2 right-0 -z-10 w-72 translate-x-1/4 -translate-y-1/2" />
      <p className="max-w-56 type-display text-4xl/display">The line that matters.</p>
    </div>
  );
}
