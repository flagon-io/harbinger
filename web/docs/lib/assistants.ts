// The assistants a page can be handed to from its Copy page menu (components/site/page-actions.tsx): each opens in a
// new tab with a prompt naming the page's markdown address, so the assistant reads the page itself and nothing else
// leaves the browser.
//
// A deliberate exception to naming the pattern, never another product (AGENTS.md): a share-style link has to say where
// it goes, so these name the assistants they open. The exception is these links alone, in this list.

export interface Assistant {
  /** the icon beside it in the menu (page-actions.tsx's) */
  id: "claude" | "chatgpt";
  title: string;
  description: string;
  /** the address it's opened at, the prompt appended, URL-encoded */
  url: string;
}

export const assistants: readonly Assistant[] = [
  {
    id: "claude",
    title: "Open in Claude",
    description: "Ask questions about this page",
    url: "https://claude.ai/new?q=",
  },
  {
    id: "chatgpt",
    title: "Open in ChatGPT",
    description: "Ask questions about this page",
    url: "https://chatgpt.com/?q=",
  },
];

/** Where an assistant is opened for a page, from the page's markdown address (absolute: the assistant fetches it). */
export function askUrl(assistant: Pick<Assistant, "url">, markdownUrl: string): string {
  return `${assistant.url}${encodeURIComponent(`Read ${markdownUrl} so I can ask questions about it.`)}`;
}
