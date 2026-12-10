import { connection } from "next/server";

import { llmsTxtHeaders } from "@harbinger/config/llms";

import { wwwLlmsTxt } from "@/lib/llms";
import { docsUrl, ownUrl } from "@/lib/site";

// What Harbinger is, for agents (lib/llms.ts), at this environment's addresses: read as it's served, never at build,
// since one image runs in every environment.
export async function GET() {
  await connection();
  return new Response(wwwLlmsTxt({ www: ownUrl(), docs: docsUrl() }), { headers: llmsTxtHeaders });
}
