import type { ReactNode } from "react";

// The workspace's security log: as wide as a list reads well, as its people's pages are.
export default function SecurityLogLayout({ children }: { children: ReactNode }) {
  return <div className="flex w-full max-w-4xl min-w-0 flex-col">{children}</div>;
}
