import type { ReactNode } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Wordmark } from "@harbinger/ui/components/wordmark";
import { cn } from "@harbinger/ui/lib/utils";

// A header's parts that run nothing in the browser, apart from HeaderActions (header-actions.tsx), whose theme toggle
// does: a page that imports only these, such as the app's root 404, which Next.js sends with every page, ships no
// script for them. Documented with HeaderActions.

/** Where a site's header sends someone into the product, on the app at app: signing in, signing up, or the app. */
export function appLinks(app: string) {
  return { signIn: `${app}/login`, signUp: `${app}/signup`, open: `${app}/` };
}

/** A header's quieter link (the site's pages, the docs, signing in): a ghost button, at shadcn's height. */
export function headerLink(className?: string): string {
  return buttonVariants({ variant: "ghost", className });
}

/**
 * The button that opens a header's menu below lg, where the links don't fit: a finger's 44 pixels square, as tall as
 * the call to action beside it, rather than shadcn's 36-pixel icon size. Hidden from lg up, where the row holds it all.
 */
export const headerMenuButton = "size-11 lg:hidden";

/**
 * A header's logo, inside its link home: the full lockup, the mark and the name, at every width, as the brand always
 * is (never the mark alone in the name's place), which names the link "Harbinger". The mark is in the brand's mark
 * color (--mark), the name in the text's. Sized by the link's text size (headerHome), a step smaller on a phone.
 */
export function HeaderLogo() {
  return <Wordmark markColor="var(--mark)" />;
}

/** The link home around HeaderLogo: its size, a step smaller on a phone, and a finger's 44 pixels tall there. */
export const headerHome = "flex shrink-0 items-center text-2xl sm:text-3xl max-sm:min-h-11";

/**
 * A header's row: the full width of the page's container, 4rem tall (--header-row), the logo at its start. Every
 * site's header is one, so each lines up with the page under it and with every other site's.
 */
export function HeaderRow({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <div className={cn("h-header-row max-w-page mx-auto flex items-center gap-6 px-4 md:px-6", className)}>
      {children}
    </div>
  );
}
