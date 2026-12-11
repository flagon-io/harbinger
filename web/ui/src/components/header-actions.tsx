import type { ReactNode } from "react";

import { appLinks, headerLink } from "@harbinger/ui/components/header-row";
import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

// The row, the logo and the links run nothing in the browser, so they're apart (header-row.tsx), and here too.
export {
  appLinks,
  headerHome,
  headerLink,
  HeaderLogo,
  headerMenuButton,
  HeaderRow,
} from "@harbinger/ui/components/header-row";

/** The header's one solid button, the way in: shadcn's default button, a finger's 44 pixels below md. */
export const headerAction = buttonVariants({ className: tapHeight });

/**
 * The right side of every site's header, the same on each: any links of the site's own (the docs' API reference), then
 * the way into the product, then the theme after a hairline, set apart as a setting rather than one more way in.
 *
 * Signing up is the one solid button in the header (headerAction), beside Sign in. For someone the app says is signed
 * in (its hint, a cookie each site reads on its server and passes as signedIn), it's Open app instead, and
 * there's no Sign in: the hint grants nothing, it only chooses which link to show. Without app (a page on the app
 * itself, or before launch) there's no way in, only the theme.
 *
 * With a menu (the site's own, its button headerMenuButton), the row folds below lg: the way in and the menu
 * stay, and the links, Sign in and the theme are the menu's to offer. Without one, everything shows at every width.
 */
export function HeaderActions({
  app,
  signedIn = false,
  links,
  menu,
  className,
}: {
  /** the app's address, in this environment */
  app?: string;
  /** whether the app's signed-in hint is there */
  signedIn?: boolean;
  /** the site's own links before the way in, each a headerLink */
  links?: ReactNode;
  /** the site's menu below lg, which offers what the row folds away there */
  menu?: ReactNode;
  className?: string;
}) {
  const folds = menu ? "max-lg:hidden" : undefined;
  const to = app === undefined ? undefined : appLinks(app);
  return (
    <div className={cn("flex shrink-0 items-center gap-2", className)}>
      {links && <div className={cn("flex items-center gap-1", folds)}>{links}</div>}
      {to &&
        (signedIn ? (
          <a href={to.open} className={headerAction}>
            Open app
          </a>
        ) : (
          <>
            <a href={to.signIn} className={headerLink(folds)}>
              Sign in
            </a>
            <a href={to.signUp} className={headerAction}>
              Sign up
            </a>
          </>
        ))}
      {(to || links) && <span aria-hidden className={cn("bg-border ms-3 h-5 w-px", folds)} />}
      <ThemeToggle className={folds} />
      {menu}
    </div>
  );
}
