import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

// Every app's 404, in the design system's own tokens: without it, Next.js serves its built-in page, whose inline
// styles paint the body from the OS's color scheme rather than the theme.
export function NotFound({ home = "/" }: { home?: string }) {
  return (
    <main id="content" className="flex flex-1 items-center justify-center p-6">
      <Empty>
        <EmptyHeader>
          <p className="text-muted-foreground text-sm font-medium tracking-widest uppercase">404</p>
          <EmptyTitle className="type-heading text-3xl">There&apos;s nothing here</EmptyTitle>
          <EmptyDescription>The page doesn&apos;t exist, or you don&apos;t have access to it.</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <a href={home} className={buttonVariants({ variant: "outline" })}>
            Go home
          </a>
        </EmptyContent>
      </Empty>
    </main>
  );
}
