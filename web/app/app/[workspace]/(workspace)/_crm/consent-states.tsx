import { MailIcon, MessageSquareIcon } from "lucide-react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api } from "@/lib/api";
import { formatPhone } from "@/lib/contacts";
import { type ConsentState, byAddress, channelLabel, consentLabel, suppressedLabel } from "@/lib/messaging";

import { recordPath } from "./data";

// What each of a contact's email addresses and numbers has agreed to receive (GET /workspaces/{id}/consent-states?
// contact_id=...): informational messages (about what they have with the workspace) and marketing, each agreed,
// opted out of or with nothing on record, and whether the address is suppressed, so nothing goes to it at all.
export async function ConsentStates({
  workspaceId,
  contactId,
  sectionId,
}: {
  workspaceId: string;
  contactId: string;
  sectionId: string;
}) {
  const res = await api<{ states: ConsentState[] }>(
    "GET",
    `${recordPath(workspaceId, "consent-states")}?contact_id=${encodeURIComponent(contactId)}`,
  );
  if (!res.ok) {
    return res.status === 404 ? null : (
      <LoadError title="What they've agreed to can't be loaded just now" requestId={res.requestId} />
    );
  }
  const addresses = byAddress(res.data.states);
  if (addresses.length === 0) {
    return null;
  }
  return (
    <SettingsSection
      id={sectionId}
      title="Messaging consent"
      description="What each of their addresses and numbers has agreed to receive. Marketing goes only where they've agreed to it; a STOP reply or an unsubscribe opts them out."
    >
      <SettingsList label="Messaging consent">
        {addresses.map((a) => (
          <ListRow
            key={`${a.channel} ${a.address}`}
            icon={a.channel === "sms" ? <MessageSquareIcon /> : <MailIcon />}
            title={
              <>
                <span className="min-w-0 break-all">{a.channel === "sms" ? formatPhone(a.address) : a.address}</span>
                <Badge variant="outline">{channelLabel(a.channel)}</Badge>
                {a.suppressed && <Badge variant="destructive">Suppressed</Badge>}
              </>
            }
            description={
              a.suppressed ? (
                suppressedLabel(a.suppressed)
              ) : (
                <>
                  Informational: {consentLabel(a.informational)} · Marketing: {consentLabel(a.marketing)}
                </>
              )
            }
          />
        ))}
      </SettingsList>
    </SettingsSection>
  );
}
