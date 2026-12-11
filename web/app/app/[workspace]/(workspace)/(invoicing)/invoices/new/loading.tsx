import { SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/form-skeleton";
import { formParts, newInvoiceIntro } from "../invoices-sections";

// A new invoice's form while the page loads: its title and line, then its parts' headings over their fields.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="New invoice">
          <p>{newInvoiceIntro}</p>
        </SettingsHeader>
      }
    >
      <div className="max-w-3xl">
        <FormSkeleton parts={formParts} />
      </div>
    </SettingsLoading>
  );
}
