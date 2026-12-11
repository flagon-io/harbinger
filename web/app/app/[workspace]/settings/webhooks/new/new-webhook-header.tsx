import { PageHeader } from "@harbinger/ui/components/page-header";

// The page's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function NewWebhookHeader() {
  return (
    <PageHeader title="Add webhook">
      <p>
        We&apos;ll send a POST request to the URL below for each event it subscribes to, signed with a secret shown
        once, as it&apos;s added, so your service can tell a delivery is ours.
      </p>
    </PageHeader>
  );
}
