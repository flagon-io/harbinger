import { LoadingRegion } from "@harbinger/ui/components/loading";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

import { myDayIntro } from "./my-day-sections";
import { StopsLoading } from "./stops-loading";

// My day while it loads: its title and line, then the day and its stops (StopsLoading).
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <SettingsHeader title="My day">
        <p>{myDayIntro}</p>
      </SettingsHeader>
      <StopsLoading />
    </LoadingRegion>
  );
}
