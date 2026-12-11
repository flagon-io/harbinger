import type { ReactNode } from "react";

import { SkeletonText } from "@harbinger/ui/components/loading";

import { FocusedCard } from "../focused-card";

/** What the page says over the form: a welcome on your first, plainly what it is on another. */
export const heading = {
  first: {
    title: "Make your first workspace",
    subtitle:
      "Welcome to Harbinger. Everything in it happens in a workspace: a business's people, data and settings. Make yours, or ask to be invited to one.",
  },
  another: {
    title: "Make a workspace",
    subtitle: "A workspace is where a business works: its people, its data, its settings. You can belong to several.",
  },
} as const;

/**
 * The page's column, centered: a card with the title and a line over the form, and what's under it. `first` is null
 * while it isn't known yet (loading.tsx), when the words are lines of the same height.
 */
export function NewWorkspaceColumn({
  first,
  footer,
  children,
}: {
  first: boolean | null;
  footer?: ReactNode;
  children: ReactNode;
}) {
  const words = first === null ? null : heading[first ? "first" : "another"];
  return (
    <FocusedCard
      title={words ? words.title : <SkeletonText className="w-64" />}
      description={
        words ? (
          words.subtitle
        ) : (
          <>
            <SkeletonText className="w-72 sm:w-104" />
            <SkeletonText className="w-72 sm:w-104" />
          </>
        )
      }
      footer={footer}
    >
      {children}
    </FocusedCard>
  );
}
