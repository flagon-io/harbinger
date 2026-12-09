import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// Beside its editor, not in it: a loading state that drew it from the editor's own module would ship the whole editor
// a second time, in the loading state's chunk.

export const hint = "A PNG, JPEG, WebP or GIF. It's cropped to a square.";

/** The picture while who you are loads: the avatar's circle, its button, and the same hint under it. */
export function AvatarEditorSkeleton() {
  return (
    <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
      <Skeleton className="size-24 rounded-full" />
      <div className="flex flex-col gap-2">
        <Skeleton className="h-8 w-40" />
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
    </div>
  );
}
