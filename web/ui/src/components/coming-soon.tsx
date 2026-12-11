import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

// The page every app shows before launch (COMING_SOON): the name and the line, and nothing to click through to, on
// shadcn's Empty. data-coming-soon marks it, so a deploy's smoke test can tell it's what production serves.
export function ComingSoon() {
  return (
    <main id="content" data-coming-soon className="flex flex-1 flex-col">
      <Empty>
        <EmptyHeader>
          <EmptyTitle>
            <h1>The platform a business runs on.</h1>
          </EmptyTitle>
          <EmptyDescription>Harbinger is being built. It isn&apos;t open yet.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    </main>
  );
}
