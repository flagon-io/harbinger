import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { NewAccessTokenFormSkeleton } from "./new-access-token-form-skeleton";
import { NewAccessTokenHeader } from "./new-access-token-header";

// The form while the scopes load: the page's words, then the form's own fields, its scopes' table as today's catalog
// has it for a workspace token (members' two, and invitations' one). A new scope adds one here in the same change.
export default function Loading() {
  return (
    <SettingsLoading header={<NewAccessTokenHeader />}>
      <NewAccessTokenFormSkeleton areas={[2, 1]} />
    </SettingsLoading>
  );
}
