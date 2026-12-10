import { SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// An agreement's form while what it needs loads: each part's heading, in its words, over its fields' boxes, then the
// buttons at the foot over the rule the form has, so nothing moves when it arrives.
export function FormSkeleton({ parts }: { parts: readonly { legend: string; fields: number }[] }) {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-10">
        {parts.map((part) => (
          <div key={part.legend} className="flex flex-col gap-4">
            <span className="font-medium">{part.legend}</span>
            {Array.from({ length: part.fields }, (_, i) => (
              <Skeleton key={i} className="h-9 w-full sm:max-w-md" />
            ))}
          </div>
        ))}
      </div>
      <div className="flex justify-end gap-2 border-t pt-4">
        <Skeleton className="h-9 w-20" />
        <Skeleton className="h-9 w-32" />
      </div>
    </div>
  );
}

/** A record's facts while they load: as many rows as it has, a term's width and a value's each. */
export function FactsLoading({ rows }: { rows: number }) {
  return (
    <div className="flex flex-col rounded-lg border">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex flex-col gap-1 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:gap-4">
          <SkeletonText className="w-24 text-sm sm:w-48" />
          <SkeletonText className="w-44 text-sm" />
        </div>
      ))}
    </div>
  );
}
