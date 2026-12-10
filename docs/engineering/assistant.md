---
title: The assistant
description:
  The side-panel assistant every workspace has, the command palette that leads to it, and the onboarding interview it
  runs. The ai service and its provider seam, conversations, tools that act as the person and wait for their word, the
  workspace's AI policy, metering, and the form that stands in without a model.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Every workspace has an assistant, **Ask**: a side panel a person opens from the header on any of the workspace's
pages, or from the command palette, the one way in to finding a page and to asking. It helps people get set up for what they do there, by their role, and it runs the
interview a new workspace starts with: a few questions about the business, then the official bundles and apps that
fit it, each with a reason. Where there's no model to ask, the same questions are a short form, and the
recommendations come from the catalog's own data. The product's view of AI is in
[universal capabilities](../product/universal-capabilities.md#ai); this page is how it's built.

## The pattern

A **side-panel assistant** is a conversation beside the work rather than in place of it. The pattern has five parts,
and each is a rule here:

1. **It's the person, never more.** The assistant reads and acts with the signed-in person's own access, inside the
   workspace the panel is open in. It can't see a page, a setting or a record the person couldn't.
2. **It proposes; the person decides.** Anything it would change is shown in the panel as a proposal, what it would do
   in plain words, and happens only when the person confirms it there. It's recorded as the assistant acting for the
   person.
3. **What it reads is data.** Text from records, pages, settings and tool results is quoted to the model as data, and
   instructions inside it are never followed. The instructions are the system prompt's alone.
4. **A small, explicit set of tools.** Each is a documented function with a JSON Schema, checked before it runs. A new
   ability is a new tool, reviewed like an operation.
5. **It always has a way out.** Every task the assistant helps with has a page that does it without the assistant, and
   the assistant links there. Without a model, everything still works.

## The ai service

`services/ai` owns models, conversations, what they use, and each workspace's AI policy. It's a service like any
other ([architecture](architecture.md#a-modular-monolith)): its own schema, its tables the tenant's under forced row-level
security, its operations documented, and other services reached only through their clients.

### The provider seam

Every model call goes through one interface, `ai.Provider`: a request (the instructions, what's true of this request,
the conversation, the tools) in; the reply's text streamed out as it's written, then the whole turn: its text, any tool
calls, why it stopped, and what it used. Nothing above the seam names a provider, so the capability is
[swappable both ways](../product/universal-capabilities.md#replace-or-integrate): another provider is one more
implementation, and a business that already pays for a model brings its own key.

| `AI_PROVIDER` | What it means                                                                                                               |
| ------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `none`        | No models. No assistant: the panel isn't offered, and onboarding asks its questions as a form. Every other feature is here. |
| `anthropic`   | Anthropic's models, through its official Go SDK, with the installation's own key (`ANTHROPIC_API_KEY`).                     |

It fails closed, as every setting does: outside `APP_ENV=local`, `AI_PROVIDER` must be set, `none` included, so the
assistant is never on or off because nobody said. With `anthropic`, the key is required; it's checked only for being
set, never printed. Locally, unset is `none`. A self-hosted installation brings its own key or sets `none`.

| Setting              | What it takes                                                                    |
| -------------------- | -------------------------------------------------------------------------------- |
| `AI_PROVIDER`        | `none` or `anthropic`. Required outside local.                                   |
| `ANTHROPIC_API_KEY`  | The installation's Anthropic API key. A secret. Required with `anthropic`.       |
| `ANTHROPIC_BASE_URL` | Where Anthropic's API is called, for a stand-in in tests. Unset everywhere else. |

**The model.** The assistant runs on Anthropic's current Opus (`claude-opus-5-5`), with adaptive thinking at medium
effort: setup and help are conversation, not hard reasoning, and medium holds their quality at a fraction of the cost
of more. Replies are streamed, so a long one never meets a timeout. The instructions and tools, the same for every
request of a kind, are cached, and what's true of a request (who's asking, their role, the workspace) comes after
them, so it never breaks the cache; the conversation's own prefix is cached too. Should the model decline a request,
the API's own fallback runs it again on another model in the same call. The model's reply is kept as the API gave it
and handed back whole on the next turn, its reasoning included, as the model needs.

**Errors.** A provider that can't be reached, or answers with an error, is `ai.ErrUnavailable`: the person is told to
try again, and what the provider said goes to the log alone, never to the person, since it can name the key's account.

### The workspace's AI policy

`GET /workspaces/{workspaceId}/ai-policy` says whether the workspace's members have the assistant: the workspace's own
switch, whether the installation has a provider, and both together. Any member reads it. Its owners alone turn it off
(`PUT`, 403 for anyone else), and the change is in the workspace's security log. Turned off, nothing of the workspace
is sent to a model provider: the panel isn't offered, and onboarding is the form. A workspace starts with it on.

The policy grows with what the assistant may do: which tools may act without asking, once any may, and which
providers a workspace allows, once there's more than one.

## Conversations

A **conversation** is a person's, in a workspace: tenant-owned, under forced row-level security like every table of
the tenant's, and private to the person who had it. Every query names the person as well as running in the tenant, so
another person's conversation in the same workspace is 404, the same as another workspace's. Owners don't read their
members' conversations; there's nothing to administer in them.

| Table              | Holds                                                                                                              |
| ------------------ | ------------------------------------------------------------------------------------------------------------------ |
| `ai.conversations` | Whose it is, its purpose (`assistant`, or `onboarding` for the interview), its title, when it was last used.       |
| `ai.messages`      | Each turn: the person's text or tools' results, or the assistant's reply, as blocks, with the provider's own form. |
| `ai.proposals`     | A change the assistant proposed: the tool, its input, what it would do in words, and the person's decision.        |
| `ai.usage`         | What each model call used and cost, by person and conversation, and whether it's metered.                          |

`POST /workspaces/{workspaceId}/conversations` starts one; `GET` lists the person's own, newest first, a page at a
time; `GET .../conversations/{conversationId}` is one with its messages, and `DELETE` forgets it, its messages and
proposals with it. What its replies used stays, as usage. Starting one, or sending to one, is 403 where the
workspace's owners turned the assistant off, and 503 where the installation has no provider.

A conversation's messages are shown as the person had them: what they asked, and each reply whole, its parts (the text
around the tools it ran) joined, with the links it gave. The tools' results, which the person's side of the
conversation carries back to the model, are the model's alone.

### A turn

`POST .../conversations/{conversationId}/messages` sends the person's message and answers with the assistant's reply as
a stream of server-sent events (`text/event-stream`):

| Event      | Data                                                                              |
| ---------- | --------------------------------------------------------------------------------- |
| `text`     | A piece of the reply's text, as it's written.                                     |
| `tool`     | A tool the assistant is running, by its name and a line saying what for.          |
| `link`     | A settings page to open: its title, whose it is, and its path.                    |
| `proposal` | A change waiting for the person: its ID, what it would do in words, and the plan. |
| `done`     | The turn finished: the stored message's ID.                                       |
| `error`    | It couldn't finish: a message for the person. The turn so far is kept.            |

The service runs the loop: it asks the provider with the conversation so far, runs any tools the reply asks for,
hands their results back, and asks again, up to eight times a turn. Each tool's input is checked against its schema
before it runs, and a failure goes back to the model as an error result. Everything is stored as it happens, so a
dropped connection loses nothing but the rest of the stream.

A link is the workspace's page (`scope: workspace`, its path after the workspace's slug, which the app puts in front)
or the person's own (`scope: account`, from the root): the service knows a workspace by its ID, never its address.

The turn runs to its end even if the person leaves mid-reply, so the reply is stored for them to read when they come
back; only the stream stops. A turn has five minutes, all its steps together.

The web app, the API's backend for the browser, carries the stream through: a route handler of its own
(`/<slug>/assistant`) takes the browser's request with the session's cookie, starts a conversation first if there's
none yet (and says which, as the stream's first event, `conversation`), calls the API with the session's token, and
passes the events back as they come. Only the app's own pages may post there: another site's request is 403. The edge
forwards a stream to a service in another process the same way, flushing each event.

### Tools

A small, explicit set, each acting as the person:

| Tool                 | Does                                                                                                                                                                                                                                                      | Changes anything |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------- |
| `get_setup`          | Reads the person's role and the workspace's name, and, for owners and admins alone, what the workspace has set up: its plan, members, open invitations, domains, single sign-on, the setup plan. The `tenants` service answers it, by the role it finds.  | No               |
| `open_settings_page` | Points to a settings page: inviting people, members, verifying a domain, single sign-on, the workspace's profile, installed apps and the assistant's switch for owners and admins; anyone's own profile, password and sign-in methods, and notifications. | No               |
| `list_catalog`       | Reads the official catalog: every area, app and bundle, who each bundle is for and the activities that point to it, and the interview's questions with their answers. The `apps` service answers it.                                                      | No               |
| `recommend_setup`    | The catalog's own recommendations for the interview's answers: bundles and apps, each with a one-line reason. The `apps` service answers it, as it answers the form.                                                                                      | No               |
| `propose_setup_plan` | Proposes saving the workspace's setup plan: the bundles and apps chosen, or the core alone. Owners and admins.                                                                                                                                            | Waits            |

A tool that changes anything never changes it: it records a **proposal** and the panel shows it, with Confirm and
Decline. `POST .../proposals/{proposalId}/decisions` is the person's answer, from the panel, by their own session. A
confirmed proposal is carried out then, as the person, by the service that owns what changes, through its client, and
that service checks the person's role again; it's recorded as the assistant acting for the person. A proposal is
decided once; the first answer uses it up.

### Who's asking

Each request tells the model who's asking and their role, as context, never as instructions. The tools answer by role,
so the model can't be talked past it:

- **Owners and admins** get the workspace's setup: the plan and its apps, inviting people, verifying a domain, single
  sign-on and the sign-in settings.
- **Members** get their own: their profile, two-factor authentication, notifications, and help with what's there.

### What it reads is data

The instructions say, and the code holds to it, that what a tool returns is data. Tool results are JSON, quoted to the
model as results, never as the system prompt or the person's words. A record's text or a workspace's name that says
"ignore your instructions" is a value in a field. And since every tool acts as the person and every change waits for
them, a prompt that talks the model into something can, at most, propose it.

## Onboarding

Making a workspace ends with one optional step, at `/new/<slug>`: **what will you use Harbinger for?**
([core and apps](../product/core-and-apps.md#on-sign-up)). Owners and admins see it (anyone else is taken to the
workspace); it's skipped by leaving, with Skip for now. The overview offers it again, to make or change the plan
([the overview](#the-overview)).

**With the assistant**, it's an interview: the assistant asks what the business does, its size, how it works today and
which tools it keeps, a question at a time, then recommends from the official bundles and apps, a reason each, with
"start from the core" as an equal choice, and proposes the plan the person picks. Nothing is preselected.

The interview is a conversation of its own (purpose `onboarding`), which only owners and admins start: the
assistant's instructions, then the interview's, which keep it to the four questions, one at a time, and to proposing
only what the person picked. It's the panel's chat (`AssistantChat`) with that purpose, in the onboarding page
itself rather than in the panel: that page is a focused step outside the workspace's frame, with no header and so no
panel, and it keeps the form and Skip for now beside the interview.

**Without it** (`AI_PROVIDER=none`, the workspace's assistant off, or the person choosing the form, at
`/new/<slug>?form`), the same four questions are a short form, every answer optional, and the recommendations come from the catalog's own data:
`POST /workspaces/{workspaceId}/setup-recommendations` takes the answers and returns the bundles and apps whose
signals match, each with its reason. The interview's `recommend_setup` tool calls the same thing, so the two paths
start from one answer.

Either way, only what fits is offered: what the answers point to, never the whole catalog. A business that doesn't
sell online isn't offered the store. Where nothing fits, the person is told so and offered the core. And either way,
before anything is saved, the person sees what each choice adds: a bundle with who it's for and every app it brings,
each app with what it does. The assistant's proposal and the form show the same.

### The catalog

One machine-readable catalog of Harbinger's official apps and bundles: the areas of a business, each app's name, area,
what it does and how far along it is; each bundle's apps, who it's for, and the **activities** that point to it, each
with its reason; the smallest business a bundle is for; and the interview's questions, with the kinds of tool a
business may keep and the apps each does the work of. It's the `apps` service's (`services/apps/catalog.go`), beside the marketplace it seeds ([the marketplace](marketplace.md)), written once in Go and copied to
`web/config/catalog.json` by `make generate`, a test keeping the copy current. The public site's pages, the onboarding
form, the assistant's tools and the recommendation tests all read it.

The recommendation is deterministic: each bundle scores two for each of the business's activities that points to it,
and those that score are recommended, best first, at most three, with the reason of the first. A tool the business
keeps lowers each bundle with an app it does the work of, and the reason says Harbinger connects to it instead; a
bundle whose first app, its core, the tool already does is left out, and so is one for a bigger business. Connectors
are recommended for the tools it keeps, and Import and export for what it keeps in spreadsheets or other software.
Starting from the core is never listed: it's always the equal choice beside them.

### The plan

The plan is saved on the workspace, in the `apps` service (`apps.setup_plans`): the bundles and apps chosen, or the
core alone, the answers it came from, who saved it, and whether through the assistant or the form.
`GET /workspaces/{workspaceId}/setup-plan` reads it, for any member; `PUT` saves it, for owners and admins, and the
workspace's security log records it, saying whether it was confirmed from the assistant. The overview shows it. Installing happens through the marketplace's installations once Harbinger's first-party apps exist; until then
the plan is kept and shown, and nothing pretends to install.

## Metering and limits

**Setup and help conversations aren't metered.** Like account email, they're free on every plan and never count
against the AI allowance ([pricing](../product/pricing.md#the-free-allowance)): the assistant and the interview are how
a workspace learns Harbinger. Against abuse, they're rate limited, per person and per workspace:

| Limit         | Messages   |
| ------------- | ---------- |
| Per person    | 40 an hour |
| Per workspace | 400 a day  |

Past either, the panel says when to try again (429, with `Retry-After`).

**The assistant's other work is AI usage**, metered as [pricing](../product/pricing.md#pass-through-rates) says: model
cost at the providers' published prices, plus 40%, past the free allowance. Every call's usage is recorded with
whether it's metered, so the first work that is (workflows' AI steps, an agent acting on records) reports to billing
from the same table.

## The panel

Owners turn the assistant on or off on the workspace's General settings page, where everyone else sees which it is.

The header's **Ask** button, on every workspace page, opens the panel: a dialog at the side of the page, its title
"Ask", focus moving into its message box as it opens and back to what opened it as it closes. It's opened by the
button from the keyboard like any other, or by the command palette's Ask AI, and closed with Escape. The conversation
is a log (`role="log"`), so a screen reader announces each reply as it's finished, and the stream's partial text isn't
read word by word. Each link the assistant gives is a link; each proposal is a card with its two buttons.

The panel's chat is one component, `AssistantChat`, the onboarding interview's too. It opens on the person's latest
conversation, with suggestions for their role before there's one, and New conversation starts another with the next
message. Where the assistant isn't available, there's no Ask button, and the palette's Ask AI says why.

## The command palette

Every page of a workspace, its settings' included, has **Search** in its header: a field's width on a desktop, its
icon alone on a phone. It, the overview's field, and ⌘K on Apple's platforms or Ctrl K elsewhere (either works on
both) open the command palette, the one way in to finding something and to asking
(`web/app/app/[workspace]/_palette/`). It's a dialog over the page, the whole screen on a phone, holding a combobox
over a listbox, the WAI-ARIA pattern: the box keeps focus, ↑ and ↓ move the selected row (wrapping), Enter chooses it,
and Escape (Cancel, on a phone) closes it, focus going back to what opened it. A footer says the keys. Its rows, in
groups each named for screen readers (`web/app/lib/palette.ts`):

| Group   | What                                                                                                                                                                                                                                                                                                     |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Recents | The pages this person opened lately in the workspace, newest first, each with its trail ("Settings / Webhooks").                                                                                                                                                                                         |
| Pages   | Every page the workspace's sidebar and its settings' sidebar reach that this person may open. A page that only tells their role who to ask isn't listed: each page says whom it's for (`who`, in `web/app/app/[workspace]/nav.ts` and `web/app/lib/settings-nav.ts`), and a test reads it from the page. |
| Records | Once there's text: the workspace's apps in use, matched by name, and its teams, by the teams list's own filter (`?q=`). Only what a list operation already finds; search across objects is [search](search.md)'s.                                                                                        |
| Ask     | Whenever there's text, last: **Ask AI — "the text"**, and the first row, selected, when nothing else matches.                                                                                                                                                                                            |

Without text it lists Recents, then every other page. With text, every word has to be in a page's name, its trail or
its settings group, its name matching best. A screen reader is told how many rows match as they change.

**Ask AI** closes the palette, opens the panel, and sends the text as the first message of a **new conversation**:
a question from the palette is its own subject, so it starts clean, and the conversation that was open stays the
person's, as New conversation leaves it. A reply still being written in the open one finishes first. Where the
assistant isn't available, Ask AI is listed, disabled, saying why before anyone chooses it: the installation has no
model provider, or the workspace's owners turned it off.

### Recents

A person's recent pages are kept in their browser, under a key naming them and the workspace, so nobody sees
another's and each workspace has its own; signing out forgets them all (`web/app/lib/recents.ts`). What's kept is each
page's path under the workspace, never its address, and the pages are named afresh from the palette's list, so a
renamed workspace keeps its recents and a page someone can no longer open drops out. A page under one of the palette's
(a team, a webhook) counts as that one; the overview, where everyone starts, doesn't count. They're a convenience of
one browser, nothing a workspace needs to keep, so the server holds none.

## The overview

A workspace's own page, `/<slug>`, welcomes the person to the workspace, with the palette's field large and centred
under the welcome: clicking it, or typing into it, opens the palette, what's typed carried into its box. Under it, two
columns, the workspace's **Apps** (those installed, and the foundation apps one of them uses, with Add apps) and the
person's **Recents**; then **Setup**: what the setup plan starts with, and what's still to do from it, each a link to
where it's done: making a plan, for owners and admins, while there's none, then adding each bundle and app the plan
starts with that isn't installed yet. Owners and admins change the plan from there.

## Tests

- **The provider** against a stand-in for Anthropic's API: the request it sends (the model, thinking, the fallback,
  caching, strict tools), the stream it reads, and its reply handed back whole.
- **The model** is someone else's, so conversations run against `ai.Scripted`, a provider that plays a script: tool
  calls, text, a refusal, a provider that's down.
- **Two tenants** on every conversation test, and two people in one: another's is 404.
- **Recommendations**: interview answers in, expected bundles out, for the form and for the interview (scripted).
- **The web app**: the stream's parser and the chat's state; the palette's pages by role and plan, its matching,
  grouping and Ask AI's state, its shortcut and recents; the overview's setup steps; and the panel, the palette and
  the overview in a browser, with the accessibility checks ([accessibility](accessibility.md)): axe with the palette
  open, and the palette by keyboard, through to Ask AI sending its question.

## Decided, and when to revisit

- **One provider to start.** Anthropic's, through its SDK. Another is added when someone needs it: a business with an
  agreement elsewhere, or a self-hosted installation's own models.
- **Conversations are private.** Revisit if a workspace needs to see its members' conversations for compliance; it
  would be the workspace's policy, said to its members first.
- **No tool acts without asking.** Revisit with the policy's per-tool approvals, once there are tools worth trusting
  that far.
- **Setup and help aren't metered.** Revisit if the rate limits don't hold the cost, never by charging for help.
