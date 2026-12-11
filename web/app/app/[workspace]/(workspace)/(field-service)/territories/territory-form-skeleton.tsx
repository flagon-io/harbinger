import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton } from "@/app/(account)/settings/_settings/settings-header";

// A territory's form while it loads, drawn on the server: its name and color, where it is (the postal codes and the
// map), the route days, the technicians and the depot, then its buttons. No client code, so it's safe in a loading.tsx.
export function TerritoryFormSkeleton() {
  return (
    <div className="flex flex-col gap-8">
      <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
        <Skeleton className="h-9 w-full" />
        <Skeleton className="h-9 w-20" />
      </div>
      <div className="flex flex-col gap-3">
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-96 w-full" />
      </div>
      <Skeleton className="h-5 w-3/4" />
      <Skeleton className="h-16 w-full" />
      <div className="grid gap-4 sm:grid-cols-2">
        <Skeleton className="h-9 w-full" />
        <Skeleton className="h-9 w-full" />
      </div>
      <div className="flex justify-end gap-2 border-t pt-4">
        <ButtonSkeleton />
        <ButtonSkeleton className="w-28" />
      </div>
    </div>
  );
}
