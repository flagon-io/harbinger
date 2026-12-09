"use client";

import { MonitorIcon, MoonIcon, SmartphoneIcon, SunIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";

import { plainTextDocument, plainTextHeight, type Scheme } from "@/lib/emails";

type Width = "desktop" | "phone";

// How wide each preview is: a mail client's reading pane, and a phone's screen.
const widths: Record<Width, number> = { desktop: 640, phone: 375 };

// An email as a mail client draws it, in a sandboxed iframe that runs nothing, at a desktop's width or a phone's, in
// a light client or a dark one. Every email is plain text, so the client picks the font and colors: both schemes are
// the client's, not the email's.
export function EmailFrameView({
  from,
  to,
  subject,
  text,
}: {
  from: string;
  to: string;
  subject: string;
  text: string;
}) {
  const [width, setWidth] = useState<Width>("desktop");
  const [scheme, setScheme] = useState<Scheme>("light");
  // How wide the message really is: the desktop's 640 shrinks to fit a narrow screen, and its text grows taller.
  const message = useRef<HTMLDivElement>(null);
  const [drawn, setDrawn] = useState<number>(widths.desktop);
  useEffect(() => {
    const el = message.current;
    if (!el) return;
    const observer = new ResizeObserver(() => setDrawn(el.clientWidth));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  return (
    <figure className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <ButtonGroup aria-label="Width">
          <Choice pressed={width === "desktop"} onClick={() => setWidth("desktop")}>
            <MonitorIcon data-icon="inline-start" />
            Desktop
          </Choice>
          <Choice pressed={width === "phone"} onClick={() => setWidth("phone")}>
            <SmartphoneIcon data-icon="inline-start" />
            Phone
          </Choice>
        </ButtonGroup>
        <ButtonGroup aria-label="Mail client's theme">
          <Choice pressed={scheme === "light"} onClick={() => setScheme("light")}>
            <SunIcon data-icon="inline-start" />
            Light
          </Choice>
          <Choice pressed={scheme === "dark"} onClick={() => setScheme("dark")}>
            <MoonIcon data-icon="inline-start" />
            Dark
          </Choice>
        </ButtonGroup>
      </div>
      <div className="overflow-x-auto rounded-xl border bg-muted p-4">
        <div
          ref={message}
          className="mx-auto overflow-hidden rounded-lg border bg-background shadow-sm"
          style={{ width: widths[width], maxWidth: width === "phone" ? undefined : "100%" }}
        >
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 border-b px-4 py-3 text-sm">
            <dt className="text-muted-foreground">From</dt>
            <dd className="truncate text-foreground">{from}</dd>
            <dt className="text-muted-foreground">To</dt>
            <dd className="truncate text-foreground">{to}</dd>
            <dt className="text-muted-foreground">Subject</dt>
            <dd className="font-medium text-foreground">{subject}</dd>
          </dl>
          <iframe
            title={`${subject}, as a mail client shows it`}
            sandbox=""
            srcDoc={plainTextDocument(text, scheme)}
            className="block w-full"
            style={{ height: plainTextHeight(text, Math.min(drawn, widths[width])) }}
          />
        </div>
      </div>
      <figcaption className="text-sm text-muted-foreground">
        {width === "desktop" ? "Up to 640" : "375"} pixels wide, in a {scheme} client. Sent as plain text, so each
        client draws it in its own font and theme.
      </figcaption>
    </figure>
  );
}

function Choice({ pressed, onClick, children }: { pressed: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <Button variant={pressed ? "secondary" : "outline"} size="sm" aria-pressed={pressed} onClick={onClick}>
      {children}
    </Button>
  );
}
