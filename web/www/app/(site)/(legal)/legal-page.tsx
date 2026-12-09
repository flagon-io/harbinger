// A page of fine print. Each is a placeholder until its text is written: the page is here, and linked, so the site
// has its shape.
export function LegalPage({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <main id="content" className="mx-auto flex w-full max-w-measure flex-1 flex-col gap-6 px-4 py-16 md:px-6">
      <h1 className="type-heading text-4xl">{title}</h1>
      <p className="text-sm text-muted-foreground">Not yet published.</p>
      <div className="flex flex-col gap-4 text-pretty text-muted-foreground">{children}</div>
    </main>
  );
}
