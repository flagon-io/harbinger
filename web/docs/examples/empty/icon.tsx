import { UsersIcon } from "lucide-react";

import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

export default function EmptyIcon() {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <UsersIcon />
        </EmptyMedia>
        <EmptyTitle>No members</EmptyTitle>
        <EmptyDescription>Invite people to work here.</EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
