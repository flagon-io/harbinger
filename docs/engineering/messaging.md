---
title: Messaging
description: >-
  How a workspace sends email and texts to its contacts: senders, templates, the consent ledger, the checks every send
  passes, quiet hours, the providers, their callbacks, and the message log.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

The messaging service (`services/messaging`, [its README](../../services/messaging/README.md)) is the one way anything
in Harbinger reaches a workspace's contacts: an app's reminder, a workflow's step, a member writing to a customer, an
agent. It's in the core, since every app needs it, and it knows no domain: a message is about a record of any app, by
its object key and ID, and its words come from the app's template. Members' own notifications are
[notifications'](notifications.md), and a person's account email is identity's.

## The model

- **A sender** is an email address at one of the workspace's verified domains, or a number from the text provider, in
  E.164. It has a name (an email's From name and a marketing text's signature), the purposes it may send
  (informational, marketing, or both) and, for a number, where its carrier registration stands: a provider's carriers
  deliver texts only from a number registered for what they're for, so a number sends only once it's `approved`. Each
  channel has a default sender, which a message that names none comes from.
- **A template** has a key, unique in the workspace, which apps and workflows send by; a purpose, fixed once it's made;
  whether it's urgent; and its words for email (a subject and a body) and for texts, with `{{ variables }}`. A change
  to the words is a new version; a message keeps the version it was made from. Marketing can't be urgent.
- **A message** is one email or text to one address, from a sender, for a purpose, rendered when it's made: its
  template and version, its variables, its subject and body, its contact and the record it's about. It moves through
  `queued`, `held`, `sending`, `sent` and `delivered`, or ends `failed`, `blocked`, `cancelled` or `expired`, each move
  logged with why. A send's `key` makes it once: the same key again answers the message it made.
- **The consent ledger** is appended, never changed: each entry is an address agreeing to (`granted`), or taking back
  (`revoked`), a channel and purpose, with how (a form, an import, the portal, a member, a signed agreement, a STOP or
  START reply, an unsubscribe link, a provider's report), where, the words they agreed to, and when; with a form's,
  the address it was sent from and that address's approximate location
  ([the client's location](architecture.md#requests)). An address's state
  is its newest entry. **Suppression** is apart from it: an address that bounced, complained or can't be reached gets
  nothing on that channel, whatever it agreed to.

## The checks every send passes

A message is checked when it's made and again just before it goes, so a STOP that arrives while it waits still stops
it. In order, the first that refuses decides:

1. its sender is still there, and a provider sends its channel;
2. the address isn't suppressed on the channel, and hasn't revoked the purpose;
3. marketing has a grant on record: a contact form's, an import's, never assumed;
4. the sender may send the purpose, and a number is registered;
5. marketing email has the workspace's postal address to carry;
6. a text that isn't urgent informational is inside the workspace's window in the recipient's day (8 a.m. to 8 p.m.
   unless the workspace changes it), in the message's time zone or the workspace's;
7. the [jurisdiction rules](compliance.md) for the recipient's region allow it: the consent each requires (informational
   texts need prior express consent in the US; marketing texts, written consent), their hours, and the attempts made
   to the address in the last seven days;
8. the workspace hasn't sent its rate this minute (60 unless it changes it).

A refusal that time cures (outside the window, the rate, too many attempts today) **holds** the message until it may go,
and it's sent then, or `expired` once it's past its `expires_at`. Any other **blocks** it, with its reason. Email isn't
held for quiet hours: it waits in an inbox. A message records the rules its last check applied.

## Sending

Making a message writes it and an [outbox](events.md#the-outbox) entry in one transaction, due at its `not_before`;
the outbox delivers it right after the commit, or at its time. The delivery locks the message, checks it again, marks
it `sending`, and hands it to its channel's provider outside the transaction, with the message's ID as the provider's
idempotency key, so a retry never sends twice. A provider's permanent refusal fails it (an unreachable number is
suppressed; one that replied STOP at the carrier is revoked); anything else is retried on the message's own schedule,
then failed `provider_unavailable`.

| Provider | Channel | How                                                                                            |
| -------- | ------- | ---------------------------------------------------------------------------------------------- |
| Resend   | email   | `POST /emails`, tagged with the workspace and message, which its webhooks send back.           |
| Twilio   | texts   | `POST .../Messages.json`, with a status callback naming the workspace.                         |
| `log`    | both    | Logs that it sent, and reports it delivered: for local, test and staging installs, no network. |

Marketing gets its way out as it's sent: a text its sender's name and "Reply STOP to opt out."; an email a footer with
the postal address and an unsubscribe link, and the `List-Unsubscribe` and `List-Unsubscribe-Post` headers for one
click (RFC 8058). The link's token is kept only as its SHA-256.

## What comes back

- **Twilio's status callbacks** (`/messaging-callbacks/twilio/{workspaceId}/status`) and **inbound texts**
  (`.../inbound`) are checked by their `X-Twilio-Signature`, over the public URL and the form. STOP (and its synonyms)
  revokes every purpose for the number, START grants informational texts again, HELP answers with who's texting and
  how to stop; a provider's retry of the same inbound message gets no second answer.
- **Resend's webhooks** (`/messaging-callbacks/resend`) are checked by their signature, within five minutes. A bounce
  suppresses the address; a complaint suppresses it and revokes marketing.
- **Unsubscribe links** (`/unsubscribes/{workspaceId}/{token}`) show a page that confirms, and take the one-click POST.

Each is recorded on the message's log and, for consent, in the ledger, as `provider_report`, `keyword` or
`unsubscribe`.

## Events

`message.sent`, `message.delivered`, `message.failed` (failed, blocked or expired), `message.held` and
`consent.changed`, each public under `messages:read` or `consents:read`, so a workflow or a webhook can follow them
([events](events.md)).

## For other services, and the app

Other services send through messaging's client (`Client.Send`, over `POST /message-sends`), never to a provider, and
read a contact's or a record's messages with `Client.Timeline`. In the app, a workspace's settings have Messaging
(sending settings, senders and templates), and a contact's and a customer's pages show their messages; a contact's
also shows what each of their addresses has agreed to.
