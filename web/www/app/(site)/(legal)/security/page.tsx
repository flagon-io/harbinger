import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";

import { LegalPage } from "../legal-page";

export const metadata: Metadata = publicPage({ title: "Security", path: "/security" });

export default function Security() {
  return (
    <LegalPage title="Security">
      <p>
        How Harbinger keeps your data safe, and how to report a vulnerability, is being written. It will be published
        here before Harbinger opens.
      </p>
    </LegalPage>
  );
}
