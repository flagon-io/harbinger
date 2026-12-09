import { join } from "node:path";

import { loadEnvironment } from "@harbinger/config";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { GalleryToaster } from "@/components/gallery/toaster";
import { getMDXComponents } from "@/components/mdx";
import { Columns } from "@/components/site/columns";
import { PageActions } from "@/components/site/page-actions";
import { PageCredits } from "@/components/site/page-credits";
import { PageSidebar } from "@/components/site/sidebar";
import { Toc } from "@/components/site/toc";
import { sectionNodes } from "@/components/site/tree";
import { docsPage } from "@/lib/metadata";
import { historyOf } from "@/lib/page-history";
import { loadReference, withReference } from "@/lib/reference/load";
import { sectionOf } from "@/lib/sections";
import { pageFile } from "@/lib/page-file";
import { urls } from "@/lib/site";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

// A page: its section's pages at the left, the page in the middle under its section's name, and what's on it at the
// right (Design system > Baselines). A team page is 404 where the team's sections don't show, exactly as a missing one.
export default async function Page(props: PageProps<"/[...slug]">) {
  const { slug } = await props.params;
  const page = source.getPage(slug);
  if (!page || !isVisible(page.url)) notFound();
  const section = sectionOf(page.url);
  const { body: MDX, toc } = await page.data.load();
  // The API section lists the reference's pages too, read from the running API.
  const nodes = section ? sectionNodes(source.getPageTree(), section.url) : [];
  const sidebar = section?.url === "/api" ? withReference(nodes, await loadReference()) : nodes;
  // A team page's file, for its file's actions (lib/page-file.ts); opened in the editor here only when running locally,
  // from a checkout (this app at web/docs).
  const path = repoPath(page);
  const local = loadEnvironment(process.env) === "local";
  const file = pageFile(page.url, path, local ? join(/*turbopackIgnore: true*/ process.cwd(), "..", "..") : undefined);
  // A full page (full: true in its front matter) takes the right column's room too, for what needs it; its prose keeps
  // the measure.
  const full = page.data.full === true;

  return (
    <Columns
      rail={section ? <PageSidebar section={section.url} nodes={sidebar} /> : null}
      toc={<Toc toc={toc} />}
      full={full}
      className="py-8"
    >
      <article className={full ? "mx-auto" : "mx-auto max-w-measure"}>
        {/* The title with its actions at its right, top-aligned with its first line: a long title wraps beside them,
            and they never move under it. Then the description as its subtitle, and the credits across the page. */}
        <header className="border-b pb-6">
          {section && <p className="text-sm font-semibold tracking-wide text-brand uppercase">{section.title}</p>}
          <div className="mt-2 flex items-start justify-between gap-3 sm:gap-6">
            <h1 className="min-w-0 font-display text-3xl text-balance sm:text-4xl">{page.data.title}</h1>
            <div className="shrink-0 pt-0.5 sm:pt-1">
              <PageActions markdownUrl={`${page.url}.md`} pageUrl={`${urls().docs}${page.url}`} file={file} />
            </div>
          </div>
          {page.data.description && (
            <p className="mt-3 max-w-measure text-lg/relaxed text-pretty text-muted-foreground">
              {page.data.description}
            </p>
          )}
          <PageCredits history={historyOf(path)} className="mt-5" />
        </header>
        <div className={full ? "prose-docs mt-8 [&>:not(.not-prose)]:max-w-measure" : "prose-docs mt-8"}>
          <MDX components={getMDXComponents()} />
        </div>
      </article>
      {/* The design system's live examples raise toasts, as the product's pages do. */}
      {section?.url === "/design-system" && <GalleryToaster />}
    </Columns>
  );
}

export async function generateMetadata(props: PageProps<"/[...slug]">): Promise<Metadata> {
  const { slug } = await props.params;
  const page = source.getPage(slug);
  if (!page || !isVisible(page.url)) notFound();
  return docsPage({ title: page.data.title, description: page.data.description, path: page.url });
}
