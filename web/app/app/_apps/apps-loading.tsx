import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { appSections, appsSection } from "./app-sections";
import { AppsHeader, NewAppHeader } from "./apps-header";

// A workspace's apps pages while they load: each drawn with the page's own header and sections, in their words, a
// skeleton where what the API says will be.

/** The list: its header, the Register button, and two apps. */
export function AppsLoading() {
  return (
    <SettingsLoading header={<AppsHeader />}>
      <SettingsSection {...appsSection} action={<ButtonSkeleton className="w-36" />}>
        <ListSkeleton label={appsSection.title} rows={[[], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}

/** A field while its form loads: its label and its control. */
function FieldSkeleton({ tall = false }: { tall?: boolean }) {
  return (
    <div className="flex flex-col gap-2">
      <Skeleton className="h-4 w-28" />
      <Skeleton className={tall ? "h-16 w-full" : "h-8 w-full sm:max-w-md"} />
    </div>
  );
}

/** The form's sections while the scopes load: General's fields, the Permissions' two lists, and where it's installed. */
function FormSkeleton() {
  return (
    <>
      <SettingsSection {...appSections.general}>
        <div className="flex flex-col gap-6">
          <FieldSkeleton />
          <FieldSkeleton tall />
          <FieldSkeleton />
          <FieldSkeleton />
        </div>
      </SettingsSection>
      <SettingsSection {...appSections.permissions}>
        <div className="flex flex-col gap-6">
          <Skeleton className="h-40 w-full rounded-lg" />
          <Skeleton className="h-40 w-full rounded-lg" />
        </div>
      </SettingsSection>
      <SettingsSection {...appSections.visibility}>
        <div className="flex flex-col gap-3">
          <Skeleton className="h-16 w-full rounded-lg" />
          <Skeleton className="h-16 w-full rounded-lg" />
        </div>
      </SettingsSection>
    </>
  );
}

/** Registering an app: its header, then the form. */
export function NewAppLoading() {
  return (
    <SettingsLoading header={<NewAppHeader />}>
      <FormSkeleton />
    </SettingsLoading>
  );
}

/** An app's page: its name, the form, its versions, its client and the danger zone. */
export function AppLoading() {
  return (
    <SettingsLoading header={<PageHeader title={<TitleSkeleton />} />}>
      <FormSkeleton />
      <SettingsSection {...appSections.publishing}>
        <ListSkeleton label="Versions" rows={[[]]} />
      </SettingsSection>
      <SettingsSection {...appSections.secrets} action={<ButtonSkeleton className="w-48" />}>
        <FactsSkeleton terms={["Client ID"]} />
      </SettingsSection>
      <SettingsSection {...appSections.listing}>
        <SkeletonText className="w-80" />
      </SettingsSection>
      <SettingsSection {...appSections.danger} destructive>
        <ListSkeleton label="Danger zone" rows={[["w-16"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
