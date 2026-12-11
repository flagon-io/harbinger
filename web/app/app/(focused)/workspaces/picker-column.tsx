import type { ReactNode } from "react";

/** What the page says over the list, known before the API answers: written once, for the page and its loading.tsx. */
export const heading = {
  title: "Choose a workspace",
  subtitle: "You're in more than one. Open the one you came for; you can switch between them at any time.",
} as const;

/** The page's column, centered: its title and line, then the list and the way to make another. */
export function PickerColumn({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-1 flex-col items-center px-4 pt-6 pb-8 sm:px-6 md:pt-12">
      <div className="flex w-full max-w-xl flex-col gap-6">
        <div className="flex flex-col gap-2 text-center">
          <h1 className="font-semibold tracking-tight text-2xl">{heading.title}</h1>
          <p className="text-sm text-balance text-muted-foreground">{heading.subtitle}</p>
        </div>
        {children}
      </div>
    </div>
  );
}
