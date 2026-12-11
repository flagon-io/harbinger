import Link from "next/link";
import type { ReactNode } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { Wordmark } from "@harbinger/ui/components/wordmark";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { RETURN_TO } from "@/lib/return-to";

/**
 * How wide an account page's column is. Signing in is two fields, so it's narrow; signing up asks for more, with hints
 * under its fields, so it's a little wider, to keep them from wrapping into a tall, thin column.
 */
export type AuthWidth = "narrow" | "wide";

/** The column's width, for each. */
export const authWidths: Record<AuthWidth, string> = { narrow: "max-w-sm", wide: "max-w-md" };

/**
 * The page around every account form: centered, under the wordmark, a card with its title and a line saying what it's
 * for over the form, as shadcn's sign-in blocks draw it. The wordmark goes home: `home` where it's given (signing in or
 * up, the site's address, since a signed-out visit to the app's / only comes back here), the app's own / otherwise (a
 * workspace, for someone signed in). `inShell` when it's drawn in your account's frame ((account)/layout.tsx), which
 * has the sidebar, the brand and the page's landmark already: the same column, without the wordmark, nearer the top.
 */
export function AuthFrame({
  width = "narrow",
  home = "/",
  inShell = false,
  title,
  subtitle,
  footer,
  children,
}: {
  width?: AuthWidth;
  /** where the wordmark goes: an address, or a path in the app */
  home?: string;
  /** drawn in your account's frame: no wordmark, and no main landmark of its own */
  inShell?: boolean;
  title: ReactNode;
  /** one line under the title */
  subtitle?: ReactNode;
  /** under the card: the way to the other form, and anything else that's not the form itself */
  footer?: ReactNode;
  children: ReactNode;
}) {
  const Column = inShell ? "div" : "main";
  return (
    <div
      className={
        inShell
          ? "flex flex-1 flex-col items-center pt-4 pb-8 md:pt-12"
          : "flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6"
      }
    >
      <Column className={`flex w-full flex-1 flex-col gap-6 ${authWidths[width]}`}>
        {inShell ? null : (
          <div className="flex justify-center">
            {home.startsWith("/") ? (
              <Link href={home} className="flex text-4xl">
                <Wordmark markColor="var(--mark)" />
              </Link>
            ) : (
              <a href={home} className="flex text-4xl">
                <Wordmark markColor="var(--mark)" />
              </a>
            )}
          </div>
        )}
        <Card>
          <CardHeader>
            <CardTitle>
              <h1>{title}</h1>
            </CardTitle>
            {subtitle && <CardDescription>{subtitle}</CardDescription>}
          </CardHeader>
          <CardContent>{children}</CardContent>
        </Card>
        {footer}
      </Column>
    </div>
  );
}

/** The hidden field carrying where to go back to once signed in (lib/return-to.ts), when there's somewhere. */
export function ReturnToField({ returnTo }: { returnTo?: string }) {
  return returnTo ? <input type="hidden" name={RETURN_TO} value={returnTo} /> : null;
}

/** The line under the card that leads to the other form: "New to Harbinger? Create an account", and back. */
export function AuthSwitch({ prompt, href, children }: { prompt: string; href: string; children: ReactNode }) {
  return (
    <p className="text-center text-sm text-muted-foreground">
      {prompt}
      <Link href={href} className={buttonVariants({ variant: "link", className: tapHeight })}>
        {children}
      </Link>
    </p>
  );
}
