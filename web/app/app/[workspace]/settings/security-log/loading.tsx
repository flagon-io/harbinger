import { SkeletonText } from "@harbinger/ui/components/loading";

import { SecurityLogLoading } from "@/app/_security-log/security-log-loading";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

// The workspace's security log while it loads, as an owner sees it: the page's title, its line (which names the
// workspace) in its type, then the log's filter and its events' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Security log">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-1/2 sm:hidden" />
        </PageHeader>
      }
    >
      <SecurityLogLoading />
    </SettingsLoading>
  );
}
