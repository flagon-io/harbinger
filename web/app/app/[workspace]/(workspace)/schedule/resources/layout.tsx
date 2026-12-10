import type { ReactNode } from "react";

// The schedule's resources, and each one's page: as wide as a list reads well.
export default function ResourcesLayout({ children }: { children: ReactNode }) {
  return <div className="flex w-full max-w-4xl min-w-0 flex-col">{children}</div>;
}
