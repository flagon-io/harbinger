// The app's llms.txt (app/llms.txt): the app's pages are a signed-in person's, so it tells an agent that lands here
// where it can work instead, the API or the MCP server, and where the docs and the site's own llms.txt are. Kept free
// of Next.js, so node --test runs it as it is.

import { llmsTxt, type LlmsSection } from "@harbinger/config/llms";

/** The install's addresses the file links to: the app's own, and the site's and the docs', where it has them. */
export type AppAddresses = { app: string; www: string | null; docs: string | null };

export function appLlmsTxt({ app, www, docs }: AppAddresses): string {
  const sections: LlmsSection[] = [
    {
      title: "App",
      summary: "For the person an agent works for: where they sign in, or sign up.",
      links: [
        { name: "Sign in", url: `${app}/login`, notes: "A person signs in here, then lands in their workspace." },
        { name: "Sign up", url: `${app}/signup`, notes: "A person makes an account here, then a workspace." },
      ],
    },
  ];
  if (docs) {
    sections.push({
      title: "Docs",
      summary: "How an agent reaches Harbinger, as markdown.",
      links: [
        { name: "Docs index", url: `${docs}/llms.txt`, notes: "Every page of the docs, by section, as markdown." },
        { name: "The API", url: `${docs}/api.md`, notes: "Everything Harbinger does, over HTTPS, in JSON." },
        {
          name: "Connect an MCP client",
          url: `${docs}/api/mcp.md`,
          notes: "Let an AI assistant work in Harbinger as the person who connects it.",
        },
      ],
    });
  }
  return llmsTxt({
    title: "Harbinger app",
    summary:
      "The signed-in product of Harbinger, the platform a business runs on: a person's workspaces, their " +
      "settings and their account. Every page here needs a person signed in.",
    details: [
      "An agent doesn't work through these pages: it calls Harbinger's API with a token, or connects to its MCP " +
        "server as the person who connected it." +
        (docs ? " The docs below say where each is, and how." : ""),
    ],
    sections,
    optional: www
      ? [{ name: "Harbinger", url: `${www}/llms.txt`, notes: "The public site's own: the product and its pricing." }]
      : [],
  });
}
