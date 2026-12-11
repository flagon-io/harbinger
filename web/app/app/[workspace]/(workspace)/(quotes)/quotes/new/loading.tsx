import { PageHeader } from "@harbinger/ui/components/page-header";

import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "../../_quotes/form-skeleton";
import { formParts, newQuoteIntro } from "../quotes-sections";

// A new quote's form while the page loads: its title and line, then its parts' headings over their fields.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="New quote">
          <p>{newQuoteIntro}</p>
        </PageHeader>
      }
    >
      <div className="max-w-3xl">
        <FormSkeleton parts={formParts} />
      </div>
    </SettingsLoading>
  );
}
