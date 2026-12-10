"use client";

import { MonitorIcon, MoonIcon, SmartphoneIcon, SunIcon } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";

import { plainTextDocument, plainTextHeight, type Scheme } from "@/lib/emails";

type Width = "desktop" | "phone";

// How wide each preview is: a mail client's reading pane, and a phone's screen.
const widths: Record<Width, number> = { desktop: 640, phone: 375 };

// An email as a mail client draws it, at a desktop's width or a phone's, in a light client or a dark one: its HTML,
// as the brand's template draws it in that scheme, or its plain text, in the client's own font and colors. Each in an
// iframe that runs nothing: no scripts, no forms, no popups. The HTML's frame shares this page's origin, so its height
// can be read from its document once it's drawn; the plain text's is worked out from the text.
export function EmailFrameView({
  name,
  from,
  to,
  subject,
  text,
  html,
  nonce,
}: {
  /** the email's name, for its frames' titles */
  name: string;
  from: string;
  to: string;
  subject: string;
  text: string;
  /** the HTML as a document for each scheme (lib/emails.ts's htmlDocument) */
  html: Record<Scheme, string>;
  /** this response's nonce, for the plain text's style sheet: a frame's srcdoc is held to the page's policy */
  nonce?: string;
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
  // The HTML's height, measured from its document whenever it's drawn again: loaded, or at another width.
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState<number>(600);
  const measure = useCallback(() => {
    const doc = frame.current?.contentDocument;
    if (doc?.body) setHeight(Math.ceil(doc.body.getBoundingClientRect().height));
  }, []);
  useEffect(() => {
    const id = requestAnimationFrame(measure);
    return () => cancelAnimationFrame(id);
  }, [measure, drawn, width]);
  return (
    <figure className="flex flex-col gap-3">
      <Tabs defaultValue="html" className="gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <TabsList>
            <TabsTrigger value="html">HTML</TabsTrigger>
            <TabsTrigger value="text">Plain text</TabsTrigger>
          </TabsList>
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
            <TabsContent value="html">
              <iframe
                ref={frame}
                title={`${name}: its HTML, as a mail client shows it`}
                sandbox="allow-same-origin"
                srcDoc={html[scheme]}
                onLoad={measure}
                className="block w-full"
                style={{ height }}
              />
            </TabsContent>
            <TabsContent value="text">
              <iframe
                title={`${name}: its plain text, as a mail client shows it`}
                sandbox=""
                srcDoc={plainTextDocument(text, scheme, nonce)}
                className="block w-full"
                style={{ height: plainTextHeight(text, Math.min(drawn, widths[width])) }}
              />
            </TabsContent>
          </div>
        </div>
      </Tabs>
      <figcaption className="text-sm text-muted-foreground">
        {width === "desktop" ? "Up to 640" : "375"} pixels wide, in a {scheme} client. Sent as HTML with its plain text
        beside it: a client shows the HTML, in the email&apos;s dark scheme where it follows the reader&apos;s, and the
        plain text where it shows no HTML.
      </figcaption>
    </figure>
  );
}

// One of a group's choices, the one pressed filled with the primary color, as the pricing estimator's presets are:
// secondary beside outline is too close to tell apart in the dark theme.
function Choice({ pressed, onClick, children }: { pressed: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <Button variant={pressed ? "default" : "outline"} size="sm" aria-pressed={pressed} onClick={onClick}>
      {children}
    </Button>
  );
}
