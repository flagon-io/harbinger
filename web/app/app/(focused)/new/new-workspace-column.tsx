import type { ReactNode } from "react";

import { SkeletonText } from "@harbinger/ui/components/loading";

/** What the page says over the form: a welcome on your first, plainly what it is on another. */
export const heading = {
  first: {
    eyebrow: "Welcome to Harbinger",
    title: "Make your first workspace",
    subtitle:
      "Everything in Harbinger happens in a workspace: a business's people, data and settings. Make yours, or ask to be invited to one.",
  },
  another: {
    eyebrow: "New workspace",
    title: "Make a workspace",
    subtitle: "A workspace is where a business works: its people, its data, its settings. You can belong to several.",
  },
} as const;

/**
 * The page's column, centered: its eyebrow, title and line, the form's card, and what's under it. `first` is null while
 * it isn't known yet (loading.tsx), when the words are lines of the same height.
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
    <div className="flex flex-1 flex-col items-center px-4 pt-6 pb-8 sm:px-6 md:pt-12">
      <div className="flex w-full max-w-xl flex-col gap-6">
        <div className="flex flex-col gap-2 text-center">
          <p className="text-xs font-semibold tracking-widest text-brand uppercase">
            {words ? words.eyebrow : <SkeletonText className="mx-auto w-36" />}
          </p>
          <h1 className="font-semibold tracking-tight text-2xl">{words ? words.title : <SkeletonText className="mx-auto w-64" />}</h1>
          <p className="text-sm text-balance text-muted-foreground">
            {words ? (
              words.subtitle
            ) : (
              <>
                <SkeletonText className="mx-auto w-72 sm:w-104" />
                <SkeletonText className="mx-auto w-72 sm:w-104" />
              </>
            )}
          </p>
        </div>
        <div className="rounded-xl border p-5 sm:p-8">{children}</div>
        {footer}
      </div>
    </div>
  );
}
