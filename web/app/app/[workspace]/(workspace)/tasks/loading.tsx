import { LoadingRegion } from "@harbinger/ui/components/loading";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

import { TasksLoading } from "./tasks-loading";
import { myTasksIntro } from "./tasks-sections";

// My tasks while it loads: its title and line, then its tasks and mentions (TasksLoading).
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <SettingsHeader title="My tasks">
        <p>{myTasksIntro}</p>
      </SettingsHeader>
      <TasksLoading />
    </LoadingRegion>
  );
}
