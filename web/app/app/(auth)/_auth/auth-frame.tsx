import Link from "next/link";
import type { ReactNode } from "react";

import { Wordmark } from "@harbinger/ui/components/wordmark";

import { RETURN_TO } from "@/lib/return-to";

/**
 * How wide an account page's column is. Signing in is two fields, so it's narrow; signing up asks for more, with hints
 * under its fields, so it's a little wider, to keep them from wrapping into a tall, thin column.
 */
export type AuthWidth = "narrow" | "wide";

// The column, and the card's padding: a little less on a phone, so a 320-pixel screen keeps room for the code's six
// boxes, and a little more in the wide card, which has more to space out.
export const authWidths: Record<AuthWidth, { column: string; card: string }> = {
  narrow: { column: "max-w-sm", card: "p-5 sm:p-6" },
  wide: { column: "max-w-md", card: "p-5 sm:p-8" },
};

/**
 * What makes a control a finger's 44 pixels tall on a phone, and leaves it shadcn's height elsewhere: for every input
 * and button of the account forms.
 */
export const tapHeight = "max-sm:h-11";

/**
 * The page around every account form: centered, under the wordmark, its title and a line saying what it's for. The
 * wordmark goes home: `home` where it's given (signing in or up, the site's address, since a signed-out visit to the
 * app's / only comes back here), the app's own / otherwise (a workspace, for someone signed in). `inShell` when it's
 * drawn in your account's frame ((account)/layout.tsx), which has the sidebar, the brand and the page's landmark
 * already: the same column, without the wordmark, nearer the top.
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
  const { column, card } = authWidths[width];
  const Column = inShell ? "div" : "main";
  return (
    <div
      className={
        inShell
          ? "flex flex-1 flex-col items-center pt-4 pb-8 md:pt-12"
          : "flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6"
      }
    >
      <Column className={`flex w-full flex-1 flex-col gap-6 ${column}`}>
        <div className="flex flex-col items-center gap-6 text-center">
          {inShell ? null : home.startsWith("/") ? (
            <Link href={home} className="flex text-4xl">
              <Wordmark markColor="var(--mark)" />
            </Link>
          ) : (
            <a href={home} className="flex text-4xl">
              <Wordmark markColor="var(--mark)" />
            </a>
          )}
          <div className="flex flex-col gap-2">
            <h1 className="font-semibold tracking-tight text-2xl">{title}</h1>
            {subtitle && <p className="text-sm text-balance text-muted-foreground">{subtitle}</p>}
          </div>
        </div>
        <div className={`rounded-xl border ${card}`}>{children}</div>
        {footer}
      </Column>
    </div>
  );
}

/** The hidden field carrying where to go back to once signed in (lib/return-to.ts), when there's somewhere. */
export function ReturnToField({ returnTo }: { returnTo?: string }) {
  return returnTo ? <input type="hidden" name={RETURN_TO} value={returnTo} /> : null;
}

/** The box under the card that leads to the other form: "New to Harbinger? Create an account", and back. */
export function AuthSwitch({ prompt, href, children }: { prompt: string; href: string; children: ReactNode }) {
  return (
    <p className="rounded-xl border p-4 text-center text-sm">
      {prompt} {/* The hit area reaches past the words, to a finger's 44 pixels, without moving them. */}
      <Link
        href={href}
        className="relative text-primary underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3.5 hover:underline"
      >
        {children}
      </Link>
    </p>
  );
}
