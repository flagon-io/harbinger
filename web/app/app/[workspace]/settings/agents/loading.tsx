import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { AgentsHeader, agentsSection, connectSteps, serverSection } from "./agents-header";

// Agents and MCP while it loads, as an owner or admin sees it: the page's words, the MCP server's address with its copy
// button, how to connect in its words and the line under them, and one agent's heading over a member's row with its
// Remove.
export default function Loading() {
  return (
    <SettingsLoading header={<AgentsHeader />}>
      <SettingsSection {...serverSection}>
        <div className="flex items-center gap-2 sm:max-w-xl">
          <Skeleton className="h-9 flex-1" />
          <ButtonSkeleton className="w-8" />
        </div>
        <ol aria-label="How to connect an MCP client" className="flex list-decimal flex-col gap-2 pl-5 text-sm">
          {connectSteps.map((step) => (
            <li key={step} className="pl-1">
              {step}
            </li>
          ))}
        </ol>
        <SkeletonText className="w-full text-sm" />
      </SettingsSection>
      <SettingsSection {...agentsSection}>
        <div className="flex flex-col gap-2">
          <SkeletonText className="w-48 text-sm" />
          <ListSkeleton label="Members who authorized an app" rows={[["w-20"]]} />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
