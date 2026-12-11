import { ModuleCorners, Signal } from "@harbinger/ui/components/brand-graphics";

// A hero in small: the modules in its corners, and the signal behind.
export default function BrandGraphicsDemo() {
  return (
    <div className="relative isolate flex h-80 w-full items-center overflow-clip rounded-lg border bg-background p-12">
      <ModuleCorners />
      <Signal className="absolute top-1/2 right-0 -z-10 w-72 translate-x-1/4 -translate-y-1/2" />
      <p className="max-w-56 text-3xl font-semibold tracking-tight">The line that matters.</p>
    </div>
  );
}
