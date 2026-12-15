import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { NewRoleHeader } from "./new-role-header";

// The form while the roles to start from load: the page's words, then its fields' places.
export default function Loading() {
  return (
    <SettingsLoading header={<NewRoleHeader />}>
      <div className="flex flex-col gap-6">
        <Skeleton className="h-9 w-full sm:max-w-md" />
        <Skeleton className="h-9 w-full sm:max-w-md" />
        <Skeleton className="h-20 w-full sm:max-w-md" />
        <Skeleton className="h-9 w-full sm:max-w-md" />
        <div className="flex justify-end gap-2 border-t pt-6">
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-28" />
        </div>
      </div>
    </SettingsLoading>
  );
}
