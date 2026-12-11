import { SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { RoutePlansLoading } from "./route-plans-loading";
import { routePlansLine } from "./route-plans-sections";

// A day's route plans while they load: the page's title and its line, then the day, the form and the day's plans.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="Route plans">
          <p>{routePlansLine}</p>
        </SettingsHeader>
      }
    >
      <RoutePlansLoading />
    </SettingsLoading>
  );
}
