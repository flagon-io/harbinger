import type { Metadata } from "next";

import { publicPage } from "@/lib/metadata";
import { pages } from "@/lib/pages";

import { LegalPage } from "../legal-page";

export const metadata: Metadata = publicPage(pages.privacy);

export default function PrivacyPolicy() {
  return (
    <LegalPage title="Privacy Policy">
      <p>
        How Flagon, Inc. collects, uses and protects your data in Harbinger is being written. It will be published here
        before Harbinger opens.
      </p>
    </LegalPage>
  );
}
