import { headers } from "next/headers";

import { nonceHeader } from "@harbinger/config";

import gallery from "@/generated/emails/index.json";
import type { Email } from "@/lib/emails";

import wordmarkDark from "../../../www/public/brand/email/wordmark-bone-on-void@2x.png";
import wordmarkLight from "../../../www/public/brand/email/wordmark-void-on-bone@2x.png";

import { EmailBrowser } from "./browser";

// The email gallery, for its one page (content/docs/design-system/emails): every email in the index make generate
// writes, so a new email shows up here with nothing to write. It reads the index here, on the server, and hands the
// browser the emails as they are; the browser shows the one the page's address names.
const emails: readonly Email[] = gallery.emails;

// Who it's from: the name every email goes out under (MAIL_FROM's, per environment).
const from = "Harbinger";

// The wordmark every email shows, by its file name under www's public/brand/email: this site's own copies, as its
// policy loads images from itself alone.
const assets: Record<string, string> = {
  "wordmark-void-on-bone@2x.png": wordmarkLight.src,
  "wordmark-bone-on-void@2x.png": wordmarkDark.src,
};

/** Every email the platform sends, listed by service, the one chosen shown as a mail client draws it. */
export async function EmailGallery() {
  const nonce = (await headers()).get(nonceHeader) ?? undefined;
  return <EmailBrowser emails={emails} from={from} assets={assets} nonce={nonce} />;
}

export const emailComponents = { EmailGallery };
