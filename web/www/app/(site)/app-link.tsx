import { connection } from "next/server";
import { Suspense, type ComponentProps } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";

type Props = { path: string } & Omit<ComponentProps<"a">, "href">;

// A link into the app (signing up, say), at this environment's app: its address is read as the page is served, never
// at build, since one image runs in every environment. Until then it's the same path on www, which redirects there
// (lib/moved.ts), so the link works from its first frame.
export function AppLink({ path, ...props }: Props) {
  return (
    <Suspense fallback={<a href={path} {...props} />}>
      <AppAnchor path={path} {...props} />
    </Suspense>
  );
}

async function AppAnchor({ path, ...props }: Props) {
  await connection();
  return <a href={siteUrls(loadEnvironment(process.env)).app + path} {...props} />;
}
