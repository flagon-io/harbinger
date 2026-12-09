import type { ReactNode } from "react";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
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
 * A header's logo, inside its link home: the full lockup from sm (640 pixels) up, where there's room and the name is
 * still to be learned; below it, on a phone, the mark alone, which names the link "Harbinger home". Only one of the two
 * is ever displayed, so the link is never named twice. The mark is in the brand's mark color (--mark), the name in the
 * text's. Sized by the link's text size (headerHome).
 */
export function HeaderLogo() {
  return (
    <>
      <Wordmark markColor="var(--mark)" className="max-sm:hidden" />
      <LogoMark size={28} title="Harbinger home" className="text-mark sm:hidden" />
    </>
  );
}

/** The link home around HeaderLogo: its size, and on a phone, a finger's 44 pixels square around the mark. */
export const headerHome = "flex shrink-0 items-center text-3xl max-sm:-ms-2 max-sm:size-11 max-sm:justify-center";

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
