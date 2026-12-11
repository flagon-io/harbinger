import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";

// The step after making a workspace while the workspace and its AI policy are read: the page's question, which doesn't
// wait on either, and its card at the interview's height, whose words (the interview or the form) do.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col items-center px-4 pt-6 pb-8 sm:px-6 md:pt-12">
      <div className="flex w-full max-w-xl flex-col gap-6">
        <div className="flex flex-col items-center gap-2 text-center">
          <SkeletonText className="w-40 text-xs" />
          <h1 className="font-semibold tracking-tight text-2xl">What will you use Harbinger for?</h1>
          <SkeletonText className="w-72 max-w-full text-sm" />
        </div>
        <div className="h-112 rounded-xl border p-5 sm:p-8" />
      </div>
    </LoadingRegion>
  );
}
