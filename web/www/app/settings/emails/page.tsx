import { MailIcon } from "lucide-react";
import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { api, type Email, toSignIn } from "@/lib/api";
import { emailDescription, emailState, MAX_EMAILS } from "@/lib/emails";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";

import { ListRow, Pager, SettingsList } from "../_settings/list-row";
import { LoadError } from "../_settings/load-error";
import { SettingsHeader } from "../_settings/settings-header";
import { AddEmail } from "./add-email";
import { MakePrimary, RemoveEmail, VerifyEmail } from "./email-actions";

export const metadata: Metadata = { title: "Emails" };

// Your addresses (GET /users/me/emails), the primary first, those waiting for their code included: any verified one
// signs you in, and the primary gets your account's mail. Adding one sends it a code; one waiting can be verified
// from its row.
export default async function EmailsPage({ searchParams }: PageProps<"/settings/emails">) {
  const { cursor } = await searchParams;
  const res = await api<Email[]>("GET", listPath("/users/me/emails", cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <SettingsHeader title="Emails">
        <p>
          Any verified address signs you in with a code. Your primary address is where your account&apos;s own mail
          goes: sign-in codes and security notices.
        </p>
      </SettingsHeader>
      {res.ok ? (
        <Emails emails={res.data} cursor={typeof cursor === "string" ? cursor : undefined} next={cursorOf(res.next)} />
      ) : (
        <LoadError title="Your addresses can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

function Emails({ emails, cursor, next }: { emails: Email[]; cursor?: string; next?: string }) {
  const full = !cursor && !next && emails.length >= MAX_EMAILS;
  return (
    <SettingsSection
      id="emails"
      title="Your addresses"
      description={
        full ? `You have ${MAX_EMAILS}, the most anyone may. Remove one to add another.` : `Up to ${MAX_EMAILS}.`
      }
      action={<AddEmail disabled={full} />}
    >
      <SettingsList label="Your addresses">
        {emails.map((email) => {
          const state = emailState(email);
          const titleId = `email-${email.id}`;
          return (
            <ListRow
              key={email.id}
              icon={<MailIcon />}
              title={
                <>
                  <span id={titleId} className="min-w-0 break-all">
                    {email.email}
                  </span>
                  {state === "primary" && <Badge>Primary</Badge>}
                  {state === "unverified" && (
                    <Badge variant="outline" className="text-muted-foreground">
                      Unverified
                    </Badge>
                  )}
                </>
              }
              description={emailDescription(state)}
              actions={
                state === "primary" ? undefined : (
                  <>
                    {state === "unverified" ? (
                      <VerifyEmail email={email} titleId={titleId} />
                    ) : (
                      <MakePrimary email={email} titleId={titleId} />
                    )}
                    <RemoveEmail email={email} titleId={titleId} />
                  </>
                )
              }
            />
          );
        })}
      </SettingsList>
      <Pager base="/settings/emails" cursor={cursor} next={next} />
    </SettingsSection>
  );
}
