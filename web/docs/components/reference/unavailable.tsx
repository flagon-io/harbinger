import { CloudOffIcon } from "lucide-react";

import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

// What a reference page shows when the API's document can't be read: it's rendered from the running API, and that
// isn't answering just now. The proxy answers such a page 503, noindexed, so it's never taken for the reference.
export function ReferenceUnavailable() {
  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <CloudOffIcon />
        </EmptyMedia>
        <EmptyTitle>The reference can&apos;t be read just now</EmptyTitle>
        <EmptyDescription>
          It&apos;s rendered from the API itself, which isn&apos;t answering at the moment. Try again in a minute.
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
