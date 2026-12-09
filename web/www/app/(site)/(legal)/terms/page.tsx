import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";
import { pages } from "@/lib/pages";

import { LegalPage } from "../legal-page";

export const metadata: Metadata = publicPage(pages.terms);

export default function TermsOfService() {
  return (
    <LegalPage title="Terms of Service" updated="2026-12-09">
      <p>
        The terms you agree to when you use Harbinger are being written. They will be published here before Harbinger
        opens.
      </p>
    </LegalPage>
  );
}
