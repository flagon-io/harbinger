import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { PageHeader } from "@harbinger/ui/components/page-header";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { toSignIn } from "@/lib/api";
import { isDraft } from "@/lib/quotes";
import { signedOut } from "@/lib/result";

import { formChoices } from "../../../_quotes/choices";
import { quoteOf } from "../../../_quotes/data";
import { QuoteForm } from "../../quote-form";
import { editQuoteIntro } from "../../quotes-sections";

export async function generateMetadata({ params }: PageProps<"/[workspace]/quotes/[quoteId]/edit">): Promise<Metadata> {
  const { workspace, quoteId } = await params;
  const { res } = await quoteOf(workspace, quoteId);
  return { title: res?.ok ? `Edit ${res.data.title}` : "Edit quote" };
}

// Changing a draft, in the form that made it, with the workspace's customers, contacts and catalog to choose from, and
// its customer's places. A quote that's been sent can't be changed: its page is where it goes, to revise it there.
export default async function EditQuotePage({ params }: PageProps<"/[workspace]/quotes/[quoteId]/edit">) {
  const { workspace: slug, quoteId } = await params;
  const { workspace, res } = await quoteOf(slug, quoteId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (res.status === 404) {
    notFound();
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Edit quote" />
        <LoadError title="This quote can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const quote = res.data;
  if (!isDraft(quote.status)) {
    redirect(`/${slug}/quotes/${quote.id}`);
  }
  const choices = await formChoices(workspace.data.id, quote.customer.id);
  return (
    <>
      <PageHeader title={`Edit ${quote.title}`}>
        <p>{editQuoteIntro}</p>
      </PageHeader>
      {choices.ok ? (
        <div className="max-w-3xl">
          <QuoteForm
            slug={slug}
            workspaceId={workspace.data.id}
            quote={quote}
            customers={choices.data.customers}
            contacts={choices.data.contacts}
            items={choices.data.items}
            places={choices.data.places}
          />
        </div>
      ) : (
        <LoadError title="What a quote is made from can't be loaded just now" requestId={choices.requestId} />
      )}
    </>
  );
}
