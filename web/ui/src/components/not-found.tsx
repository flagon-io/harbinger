import { FileQuestionMarkIcon } from "lucide-react";
import type { ReactNode } from "react";

import { RequestedPath } from "@harbinger/ui/components/requested-path";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

/** A place a 404 offers to go next, with a line saying what's there. */
export type NotFoundLink = { href: string; label: string; description?: string };

/**
 * Every app's 404, on shadcn's Empty: what happened in plain words, the address that was asked for,
 * and where to go from here. The same words whether nothing is there or it's something the person can't see, so it
 * never tells anyone that something they can't open exists. Without it, Next.js serves its built-in page, whose
 * inline styles paint the body from the OS's color scheme rather than the theme.
 */
export function NotFound({
  title = "This page isn't here",
  description = "The address may be mistyped, or what was there has moved. Nothing on your side is broken.",
  home = "/",
  actions,
  links,
  linksLabel = "Elsewhere",
  showPath = true,
  landmark = true,
}: {
  title?: string;
  description?: ReactNode;
  /** where Go home leads, when no actions are given */
  home?: string;
  /** the buttons under the words, in place of Go home */
  actions?: ReactNode;
  /** more places to go, listed under the buttons */
  links?: readonly NotFoundLink[];
  /** the list's name, for assistive technology */
  linksLabel?: string;
  /** shows the address that was asked for */
  showPath?: boolean;
  /** its own <main id="content">; false inside a frame that has one, such as a workspace's */
  landmark?: boolean;
}) {
  const Root = landmark ? "main" : "div";
  return (
    <Root id={landmark ? "content" : undefined} className="flex flex-1 flex-col">
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <FileQuestionMarkIcon aria-hidden />
          </EmptyMedia>
          <EmptyTitle>
            <h1>{title}</h1>
          </EmptyTitle>
          {showPath && <RequestedPath />}
          <EmptyDescription>{description}</EmptyDescription>
        </EmptyHeader>
        <EmptyContent className="max-w-xl">
          <div className="flex flex-wrap justify-center gap-2">
            {actions ?? (
              <a href={home} className={buttonVariants({ variant: "outline" })}>
                Go home
              </a>
            )}
          </div>
          {links && links.length > 0 && (
            <nav aria-label={linksLabel} className="w-full border-t pt-6 text-start">
              <ul className="grid gap-4 sm:grid-cols-2">
                {links.map((link) => (
                  <li key={link.href}>
                    <a href={link.href} className="group flex flex-col gap-0.5 rounded-md">
                      <span className="font-medium underline-offset-4 group-hover:underline">{link.label}</span>
                      {link.description && (
                        <span className="text-muted-foreground text-sm text-pretty">{link.description}</span>
                      )}
                    </a>
                  </li>
                ))}
              </ul>
            </nav>
          )}
        </EmptyContent>
      </Empty>
    </Root>
  );
}
