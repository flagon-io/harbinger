"use client";

import { useSearchParams } from "next/navigation";
import { type MouseEvent, type ReactNode, type Ref, useEffect, useMemo, useRef } from "react";

import {
  byService,
  type Email,
  emailHref,
  emailKey,
  emailParam,
  htmlDocument,
  selectedEmail,
  serviceTitle,
} from "@/lib/emails";

import { EmailFrameView } from "./frame";

// The gallery's two parts side by side on a wide screen, the list above the preview on a narrower one: every email by
// the service that sends it, and the one chosen, as a mail client draws it. The page's address names the email
// (?email=identity/sign-in-code), so a link opens it, and choosing one adds to the history, so back and forward step
// through what was looked at; with no email named, or one no longer sent, the first is shown.
export function EmailBrowser({
  emails,
  from,
  assets,
  nonce,
}: {
  emails: readonly Email[];
  /** the name every email goes out under */
  from: string;
  /** the wordmark's file names, each to this site's copy (lib/emails.ts's htmlDocument) */
  assets: Record<string, string>;
  /** this response's nonce, for the previews' style sheets */
  nonce?: string;
}) {
  const params = useSearchParams();
  const email = selectedEmail(emails, params.get(emailParam));
  const html = useMemo(
    () =>
      email && {
        light: htmlDocument(email.html, "light", { assets, nonce }),
        dark: htmlDocument(email.html, "dark", { assets, nonce }),
      },
    [email, assets, nonce],
  );
  const preview = useRef<HTMLElement>(null);
  // The chosen email kept in view in the list, scrolling the list alone and never the page: opened from a link, it may
  // be past the list's fold.
  const list = useRef<HTMLDivElement>(null);
  const key = email && emailKey(email);
  useEffect(() => {
    const box = list.current;
    const link = box?.querySelector<HTMLElement>('[aria-current="page"]');
    if (!box || !link) return;
    const top = link.offsetTop; // from the list's top: the list is the link's offset parent
    if (top < box.scrollTop || top + link.offsetHeight > box.scrollTop + box.clientHeight) {
      box.scrollTop = top - (box.clientHeight - link.offsetHeight) / 2;
    }
  }, [key]);
  if (!email || !html) return <p>No emails yet: run make generate.</p>;

  // A plain click shows the email here, without loading the page again, and adds it to the history; a click that opens
  // a tab or a window is the browser's. Focus stays on the link. Where the list is above the preview, the preview is
  // brought into view, or nothing would seem to have happened.
  function choose(event: MouseEvent<HTMLAnchorElement>, chosen: Email) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (emailKey(chosen) === emailKey(email!)) return;
    window.history.pushState(null, "", emailHref(chosen));
    if (window.matchMedia("(min-width: 80rem)").matches) return;
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    preview.current?.scrollIntoView({ block: "start", behavior: still ? "auto" : "smooth" });
  }

  return (
    <div className="grid grid-cols-1 gap-6 not-prose xl:grid-cols-[17rem_minmax(0,1fr)] xl:items-start">
      <nav
        aria-label="Emails"
        className="xl:sticky xl:top-[calc(var(--header-row)+var(--tabs-row)+1rem)] xl:self-start"
      >
        <EmailList ref={list}>
          {byService(emails).map(([service, list]) => (
            <div key={service} className="flex flex-col gap-1">
              <p
                id={`emails-${service}`}
                className="px-3 pt-2 text-xs font-semibold tracking-wide text-brand uppercase"
              >
                {serviceTitle(service)}
              </p>
              <ul aria-labelledby={`emails-${service}`} className="flex flex-col gap-0.5">
                {list.map((e) => (
                  <li key={e.id}>
                    <a
                      href={emailHref(e)}
                      aria-current={emailKey(e) === emailKey(email) ? "page" : undefined}
                      onClick={(event) => choose(event, e)}
                      className="flex flex-col gap-0.5 rounded-md px-3 py-2 text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current=page]:bg-accent aria-[current=page]:text-accent-foreground"
                    >
                      <span className="font-medium text-foreground">{e.subject}</span>
                      <span className="truncate text-xs text-muted-foreground">{e.description}</span>
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </EmailList>
      </nav>
      <section
        ref={preview}
        aria-labelledby="email-shown"
        className="flex min-w-0 scroll-mt-[calc(var(--header-row)+var(--tabs-row)+1rem)] flex-col gap-4"
      >
        {/* Said when another email is chosen; the heading below changes with it, but isn't read out on its own. */}
        <p aria-live="polite" className="sr-only">
          Showing {email.name}
        </p>
        <header className="flex flex-col gap-3">
          <h2 id="email-shown" className="font-semibold tracking-tight text-2xl text-foreground">
            {email.name}
          </h2>
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 rounded-xl border p-4 text-sm">
            <dt className="text-muted-foreground">When it&apos;s sent</dt>
            <dd className="wrap-anywhere text-foreground">{email.description}</dd>
            <dt className="text-muted-foreground">Sent by</dt>
            <dd className="text-foreground">
              <code>services/{email.service}</code>
            </dd>
          </dl>
        </header>
        <EmailFrameView
          name={email.name}
          from={from}
          to={email.to}
          subject={email.subject}
          text={email.text}
          html={html}
          nonce={nonce}
        />
      </section>
    </div>
  );
}

// The list's own scroll: a short box above the preview on a narrow screen, and the screen's height beside it on a
// wide one. A plain container, to swap for the design system's ScrollArea once the docs' scroll areas use it.
function EmailList({ ref, children }: { ref: Ref<HTMLDivElement>; children: ReactNode }) {
  return (
    <div
      ref={ref}
      className="relative flex max-h-80 flex-col gap-3 overflow-y-auto rounded-xl border p-2 xl:max-h-[calc(100svh-var(--header-row)-var(--tabs-row)-2rem)]"
    >
      {children}
    </div>
  );
}
