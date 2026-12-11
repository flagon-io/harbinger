import { FingerprintIcon, KeyRoundIcon } from "lucide-react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { type Passkey, requestTime } from "@/lib/api";
import { MAX_PASSKEYS, passkeyKind } from "@/lib/passkeys";
import { lastUsed } from "@/lib/tokens";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { AddPasskey, RemovePasskey, RenamePasskey } from "./passkey-actions";
import { passkeysSection } from "./security-sections";

// Your passkeys and security keys (GET /users/me/passkeys), the oldest first: each its name, its kind, when it was
// added and last used, to rename or remove. None yet, what one is and a way to add your first.
export async function Passkeys({ passkeys }: { passkeys: Passkey[] }) {
  const now = await requestTime();
  const full = passkeys.length >= MAX_PASSKEYS;
  return (
    <SettingsSection
      {...passkeysSection}
      description={
        full ? `You have ${MAX_PASSKEYS}, the most anyone may. Remove one to add another.` : passkeysSection.description
      }
      action={passkeys.length > 0 && <AddPasskey disabled={full} />}
    >
      {passkeys.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FingerprintIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No passkeys yet</EmptyTitle>
            <EmptyDescription>
              A passkey lives on your device and is checked by it, so there&apos;s nothing to type, remember or have
              stolen. Some places only take one, such as the console an install&apos;s operators use.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <AddPasskey label="Add your first passkey" />
          </EmptyContent>
        </Empty>
      ) : (
        <SettingsList label="Your passkeys">
          {passkeys.map((passkey) => {
            const titleId = `passkey-${passkey.id}`;
            return (
              <ListRow
                key={passkey.id}
                icon={passkey.kind === "passkey" ? <FingerprintIcon /> : <KeyRoundIcon />}
                title={<span id={titleId}>{passkey.name}</span>}
                description={
                  <>
                    {passkeyKind(passkey.kind)} · Added <LocalTime value={passkey.created_at} /> ·{" "}
                    {lastUsed(passkey.last_used_at, now)}
                  </>
                }
                actions={
                  <>
                    <RenamePasskey id={passkey.id} name={passkey.name} titleId={titleId} />
                    <RemovePasskey id={passkey.id} titleId={titleId} />
                  </>
                }
              />
            );
          })}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
