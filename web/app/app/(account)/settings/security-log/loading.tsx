import { SecurityLogLoading } from "@/app/_security-log/security-log-loading";

import { SettingsLoading } from "../_settings/settings-header";
import { SecurityLogHeader } from "./security-log-header";

// Your security log while it loads: the page's words, then the log's filter and its events' rows.
export default function Loading() {
  return (
    <SettingsLoading header={<SecurityLogHeader />}>
      <SecurityLogLoading />
    </SettingsLoading>
  );
}
