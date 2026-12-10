import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { NewWebhookHeader } from "./new-webhook-header";

// The form while the event types load: the page's words, then its fields' places.
export default function Loading() {
  return (
    <SettingsLoading header={<NewWebhookHeader />}>
      <div className="flex flex-col gap-6">
        <Skeleton className="h-9 w-full sm:max-w-xl" />
        <Skeleton className="h-9 w-full sm:max-w-md" />
        <Skeleton className="h-24 w-full" />
        <div className="flex justify-end gap-2 border-t pt-6">
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-32" />
        </div>
      </div>
    </SettingsLoading>
  );
}
