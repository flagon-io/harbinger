import { PageSkeleton } from "../page-skeleton";

// A workspace's page while it's asked for: shown at once on a click, inside the sidebar and header, which stay.
export default function Loading() {
  return <PageSkeleton />;
}
