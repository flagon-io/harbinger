import { cache } from "react";

import { api, workspaceBySlug } from "@/lib/api";
import { isQuoteId, type Quote, quotesPath } from "@/lib/quotes";
import { noSuch } from "@/lib/result";

/**
 * The quote at /<slug>/quotes/<quoteId>, by its ID in the workspace found by the slug: once for the title and once for
 * the page, asked once. An ID that isn't a quote's is no quote, never asked about.
 */
export const quoteOf = cache(async (slug: string, quoteId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  if (!isQuoteId(quoteId)) {
    return { workspace, res: noSuch<Quote>() };
  }
  return { workspace, res: await api<Quote>("GET", quotesPath(workspace.data.id, quoteId)) };
});
