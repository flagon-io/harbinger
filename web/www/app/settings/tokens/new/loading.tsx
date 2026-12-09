import { SettingsLoading } from "../../_settings/settings-header";
import { NewTokenFormSkeleton } from "./new-token-form-skeleton";
import { NewTokenHeader } from "./new-token-header";

// The form while the scopes load: the page's words, then the form's own fields, its scopes' table as today's
// catalog has it (two areas of two scopes each). A new scope adds one here in the same change.
export default function Loading() {
  return (
    <SettingsLoading header={<NewTokenHeader />}>
      <NewTokenFormSkeleton areas={[2, 2]} />
    </SettingsLoading>
  );
}
