import { SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { TerritoryFormSkeleton } from "../territory-form-skeleton";
import { newTerritoryLine } from "../territories-sections";

// A new territory's form while it loads: the page's title and its line, and the form's parts where they'll be.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="New territory">
          <p>{newTerritoryLine}</p>
        </SettingsHeader>
      }
    >
      <TerritoryFormSkeleton />
    </SettingsLoading>
  );
}
