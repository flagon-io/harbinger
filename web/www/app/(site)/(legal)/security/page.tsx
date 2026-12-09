import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";
import { pages } from "@/lib/pages";

import { LegalPage } from "../legal-page";

export const metadata: Metadata = publicPage(pages.security);

export default function Security() {
  return (
    <LegalPage title="Security" updated="2026-12-09">
      <p>
        How Harbinger keeps your data safe, and how to report a vulnerability, is being written. It will be published
        here before Harbinger opens.
      </p>
    </LegalPage>
  );
}
