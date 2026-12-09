import { SearchXIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

// A search or filter that matched nothing: say what was searched, and offer the way back.
export default function EmptyNoResults() {
  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <SearchXIcon />
        </EmptyMedia>
        <EmptyTitle>Nothing matches “juniper”</EmptyTitle>
        <EmptyDescription>Check the spelling, or search every workspace instead of this one.</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Button variant="outline">Clear search</Button>
      </EmptyContent>
    </Empty>
  );
}
