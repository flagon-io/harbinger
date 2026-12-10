import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { llmsTxtHeaders } from "@harbinger/config/llms";

import { appLlmsTxt } from "@/lib/llms";

// Where an agent that lands on the app can work instead (lib/llms.ts), at this install's addresses: read as it's
// served, never at build, since one image runs in every install.
export async function GET() {
  await connection();
  const text = appLlmsTxt({
    app: siteUrl(process.env, "app"),
    www: siteUrl(process.env, "www"),
    docs: siteUrl(process.env, "docs"),
  });
  return new Response(text, { headers: llmsTxtHeaders });
}
