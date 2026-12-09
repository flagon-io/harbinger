import type { ReactNode } from "react";

// A component's variants or sizes side by side: each a ComponentPreview with a title, two to a row from sm up, their
// frames shorter than a page's lead example (components/gallery/preview.tsx reads data-slot).
export function VariantsGrid({ children }: { children: ReactNode }) {
  return (
    <div data-slot="variants" className="grid grid-cols-1 gap-6 sm:grid-cols-2">
      {children}
    </div>
  );
}
