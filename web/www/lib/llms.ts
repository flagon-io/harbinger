// www's llms.txt (app/llms.txt): what Harbinger is, its product, Harbinger Cloud and its pricing, for an agent, with
// links to the site's pages and to the docs' own files for agents. Kept free of Next.js, so node --test runs it as it
// is. Every address is this environment's, so the file read alone still leads somewhere.

import { llmsTxt, type LlmsLink } from "@harbinger/config/llms";

import { licenseUrl, repoUrl } from "./marketing.ts";
import { pages, type PublicPage } from "./pages.ts";
import { freeAllowance, plans } from "./pricing.ts";

/** The addresses the file links to: www's own and the docs', which name the API's and the MCP server's. */
export type WwwAddresses = { www: string; docs: string };

const page = (www: string, p: PublicPage & { title: string; description: string }): LlmsLink => ({
  name: p.title,
  url: `${www}${p.path}`,
  notes: p.description,
});

/** www's llms.txt: the product, Harbinger Cloud's plans from the pricing catalog, and the way into the docs. */
export function wwwLlmsTxt({ www, docs }: WwwAddresses): string {
  const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
  const pricing = plans.map(
    (plan) =>
      `- ${plan.name}: ${plan.price} ${plan.priceNote} (${lower(plan.priceMeans)}): ` +
      `${plan.points.map(lower).join("; ")}.`,
  );
  return llmsTxt({
    title: "Harbinger",
    summary:
      "Harbinger is the platform a business runs on: sales, service, marketing, operations, work, people, finance " +
      "and insight, as modules a workspace switches on, over a core every business needs (its people, who can do " +
      "what, its data, and an API for all of it).",
    details: [
      "It's open source under the MIT License: every module and every feature, free to run on your own servers. " +
        "Harbinger Cloud, by Flagon, Inc., runs it for you, and differs only in who runs it. Nothing is held back " +
        "for it.",
      "Harbinger Cloud's plans differ in capacity, never in features, and never price per seat:\n\n" +
        pricing.join("\n"),
      "Every workspace gets, free every month, on either plan:\n\n" +
        freeAllowance.map((a) => `- ${a.name}: ${a.amount}`).join("\n"),
      "To work in Harbinger, an agent calls its API with a token, or connects to its MCP server as the person who " +
        "connected it: the docs below say where each is, and how.",
    ],
    sections: [
      {
        title: "Product",
        summary: "What Harbinger is, how far along each module is, and what it costs.",
        links: [pages.platform, pages.cloud, pages.pricing, pages.openSource].map((p) => page(www, p)),
      },
      {
        title: "Docs",
        summary: "How to use Harbinger, build on it and run it, as markdown for agents.",
        links: [
          { name: "Docs index", url: `${docs}/llms.txt`, notes: "Every page of the docs, by section, as markdown." },
          {
            name: "Get started",
            url: `${docs}/get-started.md`,
            notes: "Sign up, make a workspace, bring your team, and connect an AI client.",
          },
          {
            name: "Plans and billing",
            url: `${docs}/get-started/plans-and-billing.md`,
            notes: "The plans, the free allowance, and how a month is billed, in full.",
          },
          { name: "The API", url: `${docs}/api.md`, notes: "Everything Harbinger does, over HTTPS, in JSON." },
          {
            name: "API reference",
            url: `${docs}/api/reference`,
            notes: "Every operation the API has: what it takes, what it returns, and an example of each.",
          },
          {
            name: "Connect an MCP client",
            url: `${docs}/api/mcp.md`,
            notes: "Let an AI assistant work in Harbinger as you, in the workspaces you choose.",
          },
        ],
      },
      {
        title: "Company",
        links: [
          page(www, pages.about),
          page(www, pages.contact),
          {
            name: "Source code",
            url: repoUrl,
            notes: "The repository: every line of Harbinger, its issues and its changes.",
          },
        ],
      },
    ],
    optional: [
      page(www, pages.changelog),
      { name: "Every docs page in full", url: `${docs}/llms-full.txt`, notes: "The docs in one file: large." },
      page(www, pages.terms),
      page(www, pages.privacy),
      page(www, pages.security),
      { name: "License", url: licenseUrl, notes: "The MIT License, which every line of the repository is under." },
    ],
  });
}
