// llms.txt: each site's guide for agents (llmstxt.org), written and read in one place so every site's says it the same
// way. The format, in order: an H1 naming the site (the one thing required), a blockquote summing it up, paragraphs of
// detail, then H2 sections, each an optional line on what it covers and a list of links, `- [name](url): notes`. A
// section called Optional holds what an agent short of context can skip.
//
// Every link is absolute, this environment's address: an agent handed the file alone, pasted into a prompt or read
// from disk, can still follow it. Kept free of Next.js, so node --test runs it as it is.

/** One link in a section's list. */
export type LlmsLink = { name: string; url: string; notes?: string };

/** An H2 section: its heading, a line on what it covers, and its links. */
export type LlmsSection = { title: string; summary?: string; links: readonly LlmsLink[] };

export type LlmsTxt = {
  /** The site's name, the H1. */
  title: string;
  /** What it is, in a sentence or two: the blockquote. */
  summary: string;
  /** Paragraphs (or markdown lists) of detail, before the sections. Never an H1 or H2: those are the format's. */
  details?: readonly string[];
  sections: readonly LlmsSection[];
  /** What an agent short of context can skip: the last section, Optional. */
  optional?: readonly LlmsLink[];
};

/** The heading of the section an agent short of context can skip. */
export const optionalSection = "Optional";

/**
 * The headers an llms.txt is served with: text/plain, as every host serves a .txt file and every browser shows one
 * (the format is markdown, but the proposal names no type of its own), and cacheable by anyone for an hour: it's the
 * same for everyone who asks, and changes only with a deploy.
 */
export const llmsTxtHeaders = {
  "Content-Type": "text/plain; charset=utf-8",
  "Cache-Control": "public, max-age=3600",
} as const;

/** The headers a page's markdown is served with (/get-started.md): text/markdown, cacheable as llms.txt is. */
export const markdownHeaders = {
  "Content-Type": "text/markdown; charset=utf-8",
  "Cache-Control": "public, max-age=3600",
} as const;

/**
 * The Link header (RFC 8288) pointing an agent from a page to what the proposal says it can read instead: the page's
 * markdown (rel="alternate" type="text/markdown"), where it has one, and the llms.txt that covers it
 * (rel="describedby").
 */
export function llmsLinkHeader(llmsTxt: string, markdown?: string): string {
  const links = markdown ? [`<${markdown}>; rel="alternate"; type="text/markdown"`] : [];
  links.push(`<${llmsTxt}>; rel="describedby"`);
  return links.join(", ");
}

// One line: a name or a note never breaks the list it's in.
const oneLine = (text: string) => text.replace(/\s+/g, " ").trim();

function absolute(url: string): string {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    throw new Error(`llms.txt links are absolute, so an agent with the file alone can follow them: ${url} isn't`);
  }
  if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
    throw new Error(`llms.txt links are http or https: ${url} isn't`);
  }
  return url;
}

function link({ name, url, notes }: LlmsLink): string {
  const text = oneLine(name).replace(/[[\]]/g, "\\$&");
  const note = notes && oneLine(notes);
  // A parenthesis or a space would end the link's address early.
  const href = absolute(url).replace(
    /[()\s]/g,
    (c) => `%${c.charCodeAt(0).toString(16).toUpperCase().padStart(2, "0")}`,
  );
  return `- [${text}](${href})${note ? `: ${note}` : ""}`;
}

/** The file, as llmstxt.org lays it out. Throws on a link that isn't absolute, or detail with a heading of its own. */
export function llmsTxt(file: LlmsTxt): string {
  const lines = [`# ${oneLine(file.title)}`, "", `> ${oneLine(file.summary)}`, ""];
  for (const detail of file.details ?? []) {
    if (/^#{1,2} /m.test(detail)) {
      throw new Error("llms.txt's details can't have an H1 or H2: those are its title and its sections");
    }
    lines.push(detail.trim(), "");
  }
  const sections = [...file.sections];
  if (file.optional?.length) {
    sections.push({ title: optionalSection, links: file.optional });
  }
  for (const section of sections) {
    if (section.links.length === 0) continue;
    lines.push(`## ${oneLine(section.title)}`, "");
    if (section.summary) lines.push(oneLine(section.summary), "");
    lines.push(...section.links.map(link), "");
  }
  return lines.join("\n");
}

/** An llms.txt read back: what a parser following llmstxt.org finds in it. */
export type ParsedLlmsTxt = {
  title: string;
  summary: string | null;
  details: string;
  sections: { title: string; summary: string; links: LlmsLink[] }[];
};

/**
 * An llms.txt read as a parser following the proposal reads one: its H1, its blockquote, the detail before the first
 * H2, and each H2's links. Throws when it has no H1 first, or a section's list has a line that isn't a link.
 */
export function parseLlmsTxt(text: string): ParsedLlmsTxt {
  const [head, ...rest] = text.replace(/^﻿/, "").split(/^## /m);
  const title = /^# (.+)\n/.exec(head);
  if (!title) {
    throw new Error("an llms.txt starts with an H1 naming the site");
  }
  const afterTitle = head.slice(title[0].length).trim();
  const quote = /^> (.+)(?:\n|$)/.exec(afterTitle);
  const sections = rest.map((block) => {
    const [heading, ...body] = block.split("\n");
    const summary: string[] = [];
    const links: LlmsLink[] = [];
    for (const line of body) {
      if (line.trim() === "") continue;
      if (!line.startsWith("- ")) {
        if (links.length > 0) throw new Error(`a line after ${heading}'s links isn't one: ${line}`);
        summary.push(line);
        continue;
      }
      const item = /^- \[((?:[^\]\\]|\\.)+)\]\(([^)\s]+)\)(?:: (.+))?$/.exec(line);
      if (!item) throw new Error(`${heading}'s list has a line that isn't a link: ${line}`);
      links.push({ name: item[1].replace(/\\(.)/g, "$1"), url: item[2], ...(item[3] ? { notes: item[3] } : {}) });
    }
    return { title: heading.trim(), summary: summary.join("\n"), links };
  });
  return {
    title: title[1],
    summary: quote ? quote[1] : null,
    details: quote ? afterTitle.slice(quote[0].length).trim() : afterTitle,
    sections,
  };
}
