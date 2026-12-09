import { FolderOpenIcon, PlusIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

export default function EmptyDemo() {
  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <FolderOpenIcon />
        </EmptyMedia>
        <EmptyTitle>No records yet</EmptyTitle>
        <EmptyDescription>Records you create in Acme Supply show up here.</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Button>
          <PlusIcon data-icon="inline-start" />
          New record
        </Button>
      </EmptyContent>
    </Empty>
  );
}
