import { SettingsHeader, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { editTerritoryLine } from "../territories-sections";
import { TerritoryFormSkeleton } from "../territory-form-skeleton";

// A territory's page while it loads: its name (the API's), its line, and its form's parts where they'll be.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title={<TitleSkeleton />}>
          <p>{editTerritoryLine}</p>
        </SettingsHeader>
      }
    >
      <TerritoryFormSkeleton />
    </SettingsLoading>
  );
}
