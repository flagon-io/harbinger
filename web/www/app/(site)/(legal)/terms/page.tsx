import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";

import { LegalPage } from "../legal-page";

export const metadata: Metadata = publicPage({ title: "Terms of Service", path: "/terms" });

export default function TermsOfService() {
  return (
    <LegalPage title="Terms of Service">
      <p>
        The terms you agree to when you use Harbinger are being written. They will be published here before Harbinger
        opens.
      </p>
    </LegalPage>
  );
}
