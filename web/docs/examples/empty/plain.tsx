import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

export default function EmptyPlain() {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>No sessions</EmptyTitle>
        <EmptyDescription>You&apos;re signed in nowhere else.</EmptyDescription>
      </EmptyHeader>
    </Empty>
  );
}
