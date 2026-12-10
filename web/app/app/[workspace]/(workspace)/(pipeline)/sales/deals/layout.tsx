import type { ReactNode } from "react";

// The deals' list, each deal's page and its forms: as wide as a list reads well.
export default function DealsLayout({ children }: { children: ReactNode }) {
  return <div className="flex w-full max-w-4xl min-w-0 flex-col">{children}</div>;
}
