import type { Metadata } from "next";
import { connection } from "next/server";

import { Appearance } from "./appearance";

export const metadata: Metadata = { title: "Appearance" };

// How Harbinger looks to you: light, dark, or following your device. Kept in this browser, not your account, so each
// device can differ; nothing to ask the API. Still drawn per request, as every page is (the root layout's metadata
// waits for the request): with nothing else that waits, Next would block the page on its metadata.
export default async function AppearancePage() {
  await connection();
  return <Appearance />;
}
