import type { Metadata } from "next";

import { PageHeader } from "@harbinger/ui/components/page-header";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { workspaceBySlug } from "@/lib/api";

import { formChoices } from "../../_quotes/choices";
import { QuoteForm } from "../quote-form";
import { newQuoteIntro } from "../quotes-sections";

export const metadata: Metadata = { title: "New quote" };

// Making a quote, a draft until it's sent, for any member: the form, with the workspace's customers, contacts and
// catalog to choose from.
export default async function NewQuotePage({ params }: PageProps<"/[workspace]/quotes/new">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const choices = await formChoices(workspace.data.id);
  return (
    <>
      <PageHeader title="New quote">
        <p>{newQuoteIntro}</p>
      </PageHeader>
      {choices.ok ? (
        <div className="max-w-3xl">
          <QuoteForm
            slug={slug}
            workspaceId={workspace.data.id}
            customers={choices.data.customers}
            contacts={choices.data.contacts}
            items={choices.data.items}
          />
        </div>
      ) : (
        <LoadError title="What a quote is made from can't be loaded just now" requestId={choices.requestId} />
      )}
    </>
  );
}
