// The page every app shows before launch (COMING_SOON): the name and the line, and nothing to click through to.
// data-coming-soon marks it, so a deploy's smoke test can tell it's what production serves.
export function ComingSoon() {
  return (
    <main
      id="content"
      data-coming-soon
      className="flex flex-1 flex-col items-center justify-center gap-6 p-16 text-center"
    >
      <p className="text-brand text-sm font-medium tracking-widest uppercase">Coming soon</p>
      <h1 className="max-w-measure type-display text-5xl leading-none text-balance md:text-7xl">
        The platform a business runs on.
      </h1>
      <p className="max-w-measure text-muted-foreground text-pretty">
        Harbinger is being built. It isn&apos;t open yet.
      </p>
    </main>
  );
}
