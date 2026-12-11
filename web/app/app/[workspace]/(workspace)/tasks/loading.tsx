import { LoadingRegion } from "@harbinger/ui/components/loading";

import { PageHeader } from "@harbinger/ui/components/page-header";

import { TasksLoading } from "./tasks-loading";
import { myTasksIntro } from "./tasks-sections";

// My tasks while it loads: its title and line, then its tasks and mentions (TasksLoading).
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <PageHeader title="My tasks">
        <p>{myTasksIntro}</p>
      </PageHeader>
      <TasksLoading />
    </LoadingRegion>
  );
}
