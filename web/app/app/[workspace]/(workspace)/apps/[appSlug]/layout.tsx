import type { ReactNode } from "react";

// An app's install screen: as wide as a list reads well, inside the marketplace's wider column.
export default function InstallScreenLayout({ children }: { children: ReactNode }) {
  return <div className="flex w-full max-w-4xl min-w-0 flex-col">{children}</div>;
}
