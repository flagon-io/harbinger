import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A quote's form while what it needs loads: each part's heading, in its words, over its fields' boxes, then the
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
        <Skeleton className="h-9 w-28" />
      </div>
    </div>
  );
}
