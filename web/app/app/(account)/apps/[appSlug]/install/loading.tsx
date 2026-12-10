import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { AuthFrame } from "@/app/(auth)/_auth/auth-frame";

// An app to install while it's asked for, drawn as the page most often is, signed in, in your account's frame: its
// title and line, its badges, what it asks for, and the workspaces to choose from.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <AuthFrame
        inShell
        width="wide"
        title={<SkeletonText className="mx-auto w-56" />}
        subtitle={<SkeletonText className="mx-auto w-64" />}
      >
        <div className="flex flex-col gap-6">
          <Skeleton className="h-5 w-40" />
          <Skeleton className="h-32 w-full rounded-lg" />
          <div className="flex flex-col gap-2">
            <Skeleton className="h-14 w-full rounded-lg" />
            <Skeleton className="h-9 w-full" />
          </div>
        </div>
      </AuthFrame>
    </LoadingRegion>
  );
}
