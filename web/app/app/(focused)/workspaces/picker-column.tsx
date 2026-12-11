import type { ReactNode } from "react";

import { FocusedCard } from "../focused-card";

/** What the page says over the list, known before the API answers: written once, for the page and its loading.tsx. */
export const heading = {
  title: "Choose a workspace",
  subtitle: "You're in more than one. Open the one you came for; you can switch between them at any time.",
} as const;

/** The page's column, centered: a card with its title and line, then the list and the way to make another. */
export function PickerColumn({ children }: { children: ReactNode }) {
  return (
    <FocusedCard title={heading.title} description={heading.subtitle}>
      {children}
    </FocusedCard>
  );
}
