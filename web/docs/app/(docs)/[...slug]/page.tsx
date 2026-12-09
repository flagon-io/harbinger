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
import { editUrl } from "@/lib/shared";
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

  return (
    <Columns
      rail={section ? <PageSidebar section={section.url} nodes={sidebar} /> : null}
      toc={<Toc toc={toc} />}
      className="py-8"
    >
      <article className="mx-auto max-w-measure">
        {section && <p className="text-sm font-semibold tracking-wide text-brand uppercase">{section.title}</p>}
        <h1 className="mt-2 font-display text-4xl">{page.data.title}</h1>
        {page.data.description && <p className="mt-3 text-lg text-muted-foreground">{page.data.description}</p>}
        <div className="mt-6 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b pb-6">
          <PageCredits history={historyOf(repoPath(page))} />
          <PageActions markdownUrl={`${page.url}.md`} editUrl={editUrl(repoPath(page))} />
        </div>
        <div className="prose-docs mt-8">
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
