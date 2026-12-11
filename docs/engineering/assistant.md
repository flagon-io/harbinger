---
title: The assistant
description:
  The side-panel assistant every workspace has, and the onboarding interview it runs. The ai service and its provider
  seam, models by role and the registry that keeps them current, conversations, tools that act as the person and wait
  for their word, the workspace's AI policy, metering, the evaluation, and the form that stands in without a model.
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
4. **A small, explicit set of tools.** Each is a documented function with a JSON Schema, checked before it runs. Two of
   them, `find_actions` and `call_action`, reach every operation the person may call
   ([general tools, bounded by the actions](#general-tools-bounded-by-the-actions)), so a new ability is a new
   operation, reviewed like any other.
5. **It always has a way out.** Every task the assistant helps with has a page that does it without the assistant, and
   the assistant links there. Without a model, everything still works.

## The ai service

`services/ai` owns models, conversations, what they use, and each workspace's AI policy. It's a service like any
other ([architecture](architecture.md#a-modular-monolith)): its own schema, its tables the tenant's under forced row-level
security, its operations documented, and other services reached only through their clients.

### The provider seam

Every model call goes through one interface, `ai.Provider`: a request (the model, what it supports, the instructions,
what's true of this request, the conversation, the tools) in; the reply's text streamed out as it's written, then the
whole turn: its text, any tool calls, why it stopped, and what it used. Nothing above the seam names a provider, and
nothing outside the model registry names a model, so the capability is
[swappable both ways](../product/universal-capabilities.md#replace-or-integrate): another provider is one more
implementation, and a business that already pays for a model brings its own key.

| `AI_PROVIDER`       | What it means                                                                                                                                                                              |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `none`              | No models. No assistant: the panel isn't offered, and onboarding asks its questions as a form. Every other feature is here.                                                                |
| `anthropic`         | Anthropic's models, through its official Go SDK, with the installation's own key (`ANTHROPIC_API_KEY`).                                                                                    |
| `openai-compatible` | Any server that speaks the OpenAI-compatible chat completions API (`AI_BASE_URL`, with `AI_API_KEY`): a gateway in front of one or more providers, or models the installation runs itself. |

It fails closed, as every setting does: outside `APP_ENV=local`, `AI_PROVIDER` must be set, `none` included, so the
assistant is never on or off because nobody said. Each provider's key is required where it's used, as the provider or
in a model setting; it's checked only for being set, never printed. Locally, unset is `none`. A self-hosted
installation brings its own key or sets `none`.

**Gateways.** A gateway, a service in front of several model providers that routes, caches, meters or redacts, fits
either way: one that speaks Anthropic's API is `anthropic` with `ANTHROPIC_BASE_URL` pointed at it; one that speaks
the OpenAI-compatible API is `openai-compatible` with `AI_BASE_URL`. Anthropic stays native either way: its own SDK,
its own features.

| Setting              | What it takes                                                                                                                     |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `AI_PROVIDER`        | `none`, `anthropic` or `openai-compatible`. Required outside local.                                                               |
| `ANTHROPIC_API_KEY`  | The installation's Anthropic API key. A secret. Required wherever `anthropic` is used.                                            |
| `ANTHROPIC_BASE_URL` | Where Anthropic's API is called: a gateway that speaks it, or a stand-in in tests. Unset: Anthropic's own.                        |
| `AI_BASE_URL`        | The OpenAI-compatible server's API, up to its version. Required with `openai-compatible`.                                         |
| `AI_API_KEY`         | Its key, sent as a bearer token. A secret. Required with `openai-compatible`.                                                     |
| `AI_MODEL_FAST`      | The fast role's model, as `<provider>:<model>`. Unset: the registry's default for the provider.                                   |
| `AI_MODEL_STANDARD`  | The standard role's, as `AI_MODEL_FAST`.                                                                                          |
| `AI_MODEL_DEEP`      | The deep role's, as `AI_MODEL_FAST`.                                                                                              |
| `AI_SETUP_ROLE`      | The role the onboarding interview runs on, for every workspace: `fast`, `standard` or `deep`. Unset: `fast`.                      |
| `AI_FALLBACK`        | A model, as `<provider>:<model>`, tried when the one asked for can't be reached. Unset: none.                                     |
| `AI_MODELS_FILE`     | A JSON file of the installation's own models, in the registry's form, for models an OpenAI-compatible server serves. Unset: none. |

### Models by role

Nothing asks for a model by name: it asks for a **role**, and the installation maps each role to a model.

| Role       | For                                                                             | Anthropic's default |
| ---------- | ------------------------------------------------------------------------------- | ------------------- |
| `fast`     | Setup, and quick, cheap work: replies a person waits on, short and frequent.    | Haiku 5.5           |
| `standard` | Most metered work: a workspace's own AI work, on Pay as you go's default.       | Sonnet 5.5          |
| `deep`     | Work that needs the most reasoning, chosen by a workspace for its metered work. | Opus 5.5            |

The mapping is configuration alone: `AI_MODEL_FAST`, `AI_MODEL_STANDARD` and `AI_MODEL_DEEP`, each
`<provider>:<model>`, or the registry's default for `AI_PROVIDER`. A role's model must be in the registry, not retired,
and one that suits the role, and its provider must have its key, or the API doesn't start, naming the setting. A
deprecated one starts, with a warning giving its retirement date. `openai-compatible` has no defaults in the registry,
since its models are the installation's: set each role, or give defaults in `AI_MODELS_FILE`.

**The onboarding interview runs on the setup role**, `AI_SETUP_ROLE`, `fast` unless it's set: the same model for
every workspace, whatever its plan, not customizable by the workspace, and free to it.

**A workspace's own AI work runs on its owners' choice**, the assistant's conversations included, on every plan: a
role, which follows the installation's mapping as models change, or one model the installation offers, which stays
that model until it retires. While they haven't chosen, it runs on the plan's default role, which the entitlements catalog gives as `ai_default_model_role`
(Free `fast`, Pay as you go `standard`; `standard` where the installation doesn't bill) and the ai service reads
through the tenants service's entitlements, never by naming a plan. An explicit choice is kept when the plan changes;
a workspace on the default follows the new plan's.

### Capabilities

Each provider declares what it supports (`Supports`), and each model in the registry what it does: streaming, strict
tool schemas, thinking (adaptive, extended or none), effort, prompt caching, the provider's own server-side
fallback, and system messages partway through a conversation. A request carries what both support, and the provider leaves out what isn't there, so a model without
thinking is asked without it, one without strict tools gets plain schemas checked by the service, and one that
doesn't stream answers whole, which the service passes on as one piece.

On Anthropic's models that support them: adaptive thinking at medium effort, chosen for setup and help, which are
conversation, not hard reasoning, and used for every route until each is measured; replies streamed, so a long one
never meets a timeout, under a high ceiling ([how long a reply is](#how-long-a-reply-is)); the instructions and
tools, the same for every request of a conversation, cached, and the conversation's own prefix cached at its last
block; and, should the model decline a request, the API's own fallback
running it again on another model in the same call. The model's reply is kept as the API gave it and handed back whole
on the next turn, its reasoning included, as the model needs.

**The conversation only grows at its end.** These models bind their reasoning to everything sent before it, the
system prompt included, and refuse it back once any of that changes. So what's true as the person sends a message (who
they are, their role, the page, the day, what they decided of earlier proposals) is kept with that message and sent
after it, as a system message where the model takes one and after their words where it doesn't, never folded into the
system prompt. A conversation longer than the latest 200 messages is cut from its start, and where it's cut moves as it
grows, so its replies are handed back without their reasoning. The OpenAI-compatible provider, whose models keep no
reasoning between requests, sends the newest message's context after the instructions.

### How long a reply is

A reply's length is set by the instructions and the effort, not by `max_tokens`. The instructions ask for a few
sentences or a short list, since the panel is small, and medium effort keeps the thinking in proportion; `max_tokens`
stays high (64,000, or the model's own output limit where that's lower) as a backstop against a runaway, never as the
way a reply is kept short. A limit sized to the reply would cut it off mid-thought: thinking counts against it, and a
turn that calls tools needs room for its reasoning before the call as well as the answer after it. A reply that does
reach the ceiling is said to have been cut short (`truncated`), never passed off as whole.

**Fallback.** `AI_FALLBACK` is a model tried when the one asked for can't be reached, before any of the reply has been
written: the turn is asked again of the fallback, and what it used is recorded as its own. The log says which model
fell back to which, never what was asked.

**Errors.** A provider that can't be reached, or answers with an error, is `ai.ErrUnavailable`: the person is told to
try again, and the log has the status alone, never what the provider said, since it can name the key's account.

### The model registry

Every model the platform knows is data, in `services/ai/models/<provider>.json`: its ID, its name, the roles it suits
and the ones it's the provider's default for, its capabilities, its prices per million tokens of each kind (input,
output, cache reads and writes, and a long-context tier where the provider charges one), its context and output limits,
and where it is in its life:

| Status       | Means                                                                                                                                           |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `available`  | Called, chosen, defaulted to.                                                                                                                   |
| `deprecated` | Still called, with a `retires_on` date. The API starts with it, warning; a workspace that chose it is told, once.                               |
| `retired`    | Gone from its provider: never called. The API doesn't start with it configured, and a workspace that chose it falls back to its plan's default. |

The role defaults, the plan defaults, the settings page's choices and the price table all read the registry, and
`AI_MODELS_FILE` adds an installation's own in the same form. Tests keep it honest without a network: every entry is
well formed; every default is available, priced and suits its role; every model the deploy files and examples name is
in it; and no model ID appears in code outside it.

### Keeping models current

Providers release, deprecate and retire models on their own schedules. Three things keep up:

- **Weekly, a workflow** (`.github/workflows/models.yml`) lists each provider's models (Anthropic's models API, with
  the `ANTHROPIC_API_KEY` repository secret; it skips, with a note, where that isn't set) and compares them with the
  registry: models listed that the registry neither offers nor ignores, the registry's models no longer listed, and
  deprecated ones retiring within sixty days. It opens one issue, **Update the model registry**, or updates the open
  one, listing each with the file to edit, and closes it once they match. A model the registry deliberately doesn't
  offer goes in its file's `ignored` list.
- **At boot**, the configured roles and fallback are checked against the registry, as above: a retired one stops the
  API, naming the setting; a deprecated one warns with its date.
- **Daily, in each workspace that chose a model**, a job checks it. Deprecated: its owners are emailed, once, with the
  date. Retired, or gone from the registry: the workspace falls back to its plan's default, its owners are emailed,
  and it's in the workspace's security log (`workspace.ai_model.retired`).

To act on the issue: add each new model with its roles, capabilities, prices and limits, from the provider's model
and pricing pages, or ignore it; mark each deprecation `deprecated` with its `retires_on`, and `retired` once it
passes; and move a role's default off anything deprecated before it retires. `make test` checks the result.

### The workspace's AI policy

`GET /workspaces/{workspaceId}/ai-policy` says whether the workspace's members have the assistant: the workspace's own
switch, whether the installation has a provider, and both together. Any member reads it. Its owners alone turn it off
(`PUT`, 403 for anyone else), and the change is in the workspace's security log. Turned off, nothing of the workspace
is sent to a model provider: the panel isn't offered, and onboarding is the form. A workspace starts with it on.

The policy also says which models the workspace runs on (`model`, null without a provider): the setup model, the
plan's default role, the owners' choice (`model_choice`: a role, a model as `provider:id`, or empty for the plan's
default), the model its metered work runs on now, each with its status and retirement date, and the options the
owners may choose from: each role, then each model of a provider the installation calls that isn't retired. Owners
change the choice with the same `PUT`; anything the installation doesn't offer is 422, and the change is in the
security log (`workspace.ai_model.chosen`).

The policy grows with what the assistant may do: which tools may act without asking, once any may, and the
workspace's own providers, [next](#next-the-workspaces-own-providers).

## Conversations

A **conversation** is a person's, in a workspace: tenant-owned, under forced row-level security like every table of
the tenant's, and private to the person who had it. Every query names the person as well as running in the tenant, so
another person's conversation in the same workspace is 404, the same as another workspace's. Owners don't read their
members' conversations; there's nothing to administer in them.

| Table              | Holds                                                                                                              |
| ------------------ | ------------------------------------------------------------------------------------------------------------------ |
| `ai.conversations` | Whose it is, its purpose (`assistant`, or `onboarding` for the interview), its model, its title, when last used.   |
| `ai.messages`      | Each turn: the person's text or tools' results, or the assistant's reply, as blocks, with the provider's own form. |
| `ai.proposals`     | A change the assistant proposed: the tool, its input, what it would do in words, and the person's decision.        |
| `ai.usage`         | What each model call used and cost, by person and conversation, its prompt version, and whether it's metered.      |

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

| Event      | Data                                                                                        |
| ---------- | ------------------------------------------------------------------------------------------- |
| `text`     | A piece of the reply's text, as it's written.                                               |
| `tool`     | A tool the assistant is running, by its name and a line saying what for.                    |
| `link`     | A page to open: a settings page, or the page showing what a read answered.                  |
| `proposal` | A change waiting for the person: its ID, what it would do in words, the plan or the action. |
| `done`     | The turn finished: the stored message's ID.                                                 |
| `error`    | It couldn't finish: a message for the person. The turn so far is kept.                      |

The service runs the loop: it asks the provider with the conversation so far, runs any tools the reply asks for,
hands their results back, and asks again, up to eight times a turn; the model is told the limit, so it can say what's
left rather than be stopped mid-task. Each tool's input is checked against its schema before it runs, and a failure
goes back to the model as an error result. Everything is stored as it happens, so a dropped connection loses nothing
but the rest of the stream.

A turn that doesn't end in an answer says so, as the stream's `error`, and the log names how it ended (`outcome`):
`capped` at eight steps, `timed_out` at five minutes, `truncated` when a reply reached its longest (a tool call it was
writing never runs, and is answered so), and `empty_reply` when the model ended its turn with nothing to show, which
isn't kept.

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

Its own tools, and the actions (every operation the person may call), each acting as the person:

| Tool                 | Does                                                                                                                                                                                                                                                      | Changes anything |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------- |
| `get_setup`          | Reads the person's role and the workspace's name, and, for owners and admins alone, what the workspace has set up: its plan, members, open invitations, domains, single sign-on, the setup plan. The `tenants` service answers it, by the role it finds.  | No               |
| `open_settings_page` | Points to a settings page: inviting people, members, verifying a domain, single sign-on, the workspace's profile, installed apps and the assistant's switch for owners and admins; anyone's own profile, password and sign-in methods, and notifications. | No               |
| `list_catalog`       | Reads the official catalog: every area, app and bundle, who each bundle is for and the activities that point to it, and the interview's questions with their answers. The `apps` service answers it.                                                      | No               |
| `recommend_setup`    | The catalog's own recommendations for the interview's answers: bundles and apps, each with a one-line reason. The `apps` service answers it, as it answers the form.                                                                                      | No               |
| `propose_setup_plan` | Proposes saving the workspace's setup plan: the bundles and apps chosen, or the core alone. Owners and admins.                                                                                                                                            | Waits            |
| `find_actions`       | Finds the [actions](#actions) for what the person wants: the API's operations they may call, by the words of their names, summaries, tags and descriptions, each with its input.                                                                          | No               |
| `call_action`        | Calls an action as the person: a read runs at once, with a link to its page; a change or a delete is proposed.                                                                                                                                            | Waits            |
| `brief`              | Reads every [briefing](#the-briefing) read the person may: what needs them, and what changed since they were last here.                                                                                                                                   | No               |

A tool that changes anything never changes it: it records a **proposal** and the panel shows it, with Confirm and
Decline. `POST .../proposals/{proposalId}/decisions` is the person's answer, from the panel, by their own session. A
confirmed proposal is carried out then, as the person, by the service that owns what changes, through its client, and
that service checks the person's role again; it's recorded as the assistant acting for the person. A proposal is
decided once; the first answer uses it up.

### General tools, bounded by the actions

The assistant works the workspace through two general tools, `find_actions` and `call_action`, rather than a narrow
tool for each thing it can do. What it may do is bounded where everything else is: by the actions themselves. Each is
an operation of the API, called as the person, so their membership, role, permissions and the token's scopes decide
it exactly as they would the person's own request, and every change or delete waits for the person's confirmation as a
proposal. The boundary lives in the actions, not in how many tools there are: a narrower tool would add nothing the
operation doesn't already check, and every new operation would need a tool of its own, written and reviewed again,
before the assistant could use it. A new ability is a new operation, documented and reviewed like any other, and the
assistant can use it the moment it lands. The setup tools above stay narrow, since they're the interview's, and the
interview never has the actions.

### Actions

The assistant runs the workspace through the API itself: every operation a person may call through it is an action,
whichever service registered it, so an app is usable from the assistant the moment it lands, with no code of the
assistant's for it. Which operations those are follows from what each already declares (`httpapi.ForAssistant`): what
an app's OAuth access token may do as a person (`auth.User`), in a workspace, in the document, and asking nothing the
assistant can't give (a recent sign-in, an operator's session). The assistant's own operations, and everything for
sessions alone, aren't among them. The MCP server derives its tools from the same document, by the same code
(`internal/mcp`).

- **As the person.** An action is served through the API's own router, edge included (`server.Handler.Act`), with the
  principal the person's own request proved, marked as through the assistant (`auth.ViaAssistant`). The edge takes such
  a request only for an action, then checks it as any of theirs: their membership, their role, single sign-on, and an
  app the workspace hasn't installed is 404. The model never chooses the workspace: the person's is filled in, and
  another's is refused before anything is asked.
- **Reads run; changes wait.** A read runs as it's asked for, its answer cut to 16 KB, with the next page's cursor
  when there's one. A change or a delete is a proposal (`kind: action`), shown with the model's summary of exactly what
  confirming does, and made only when the person confirms. Its body is checked against the operation's schema first,
  so what's wrong is said before anyone is asked. An action that deletes, sends, invites, charges, installs, revokes or
  rotates carries a caution, and its Confirm is the destructive button. What the API refuses at confirming (403 for a
  role that doesn't allow it, 404, 409, 422) is the decision's answer, in the API's words, and the proposal stays
  undecided.
- **Recorded as theirs.** Every entry an action's operation writes to the security log says it came through the
  assistant (`via`), whoever the operation names as the actor, and each confirmed change adds
  `workspace.assistant.action_taken`, naming the operation. The log shows "Ada Lovelace, through the assistant".
- **Links.** An operation answering about a record, or a list, the app shows on a page declares that page
  (`httpapi.AppPage("settings/webhooks/{webhookId}")`, its path parameters and `{id}` from the answer). A read's link
  is shown below the reply, and a confirmed change's with what it did.
- **The page.** The panel sends the page the person is on, after the workspace's slug, with each message: "this"
  means what's on it, and its record's ID goes in the action's arguments.
- **What the model is told.** The conversation's latest proposals and what came of them are in the context sent with
  each of the person's messages, beside their role, the page and when they were last here: data, never instructions.

Actions need the API's process: the assistant calls the API's handler. A process running the `ai` service without the
API has no actions, and the assistant answers and sets up without them. An action served by a service in another
process is forwarded as any request, its service token carrying `via` with the rest of the principal.

### The briefing

"What's up" is a tool (`brief`) over every read that tells a member what needs them, which marks itself
(`httpapi.Briefing()`): invitations waiting, requests to approve, the security log's latest for owners, and whatever
each installed app marks, such as today's schedule or overdue items. It reads each as the person, all at once, and
leaves out what their role can't see or the workspace hasn't installed. A read that takes `since` is asked for what
changed since the person last used the assistant. A briefing read needs nothing but the workspace, or the API doesn't
start.

### Models for setup and for work

**A conversation keeps one model for its whole life**, chosen as it starts and kept on it (`ai.conversations.model`):
every step of every turn asks that model, so every request reads the same cached prefix, and the reasoning handed back
is always the model's own. Which model depends on the conversation:

- **The onboarding interview** runs on the installation's setup role, the same for every workspace, whatever its plan
  or its owners' choice, and isn't metered.
- **The assistant's conversations** run on the workspace's own model: its owners' choice, or its plan's default, as it
  is when the conversation starts. Choosing another model changes the conversations started after it; one already
  going keeps the model it started on. Help in them isn't metered; once a turn acts in the workspace (an action's
  tool), the rest of it is the workspace's own work, and is.

**Setup hands over what it decided, never its transcript.** The interview is a conversation of its own, on the setup
model, and when it's done the workspace's conversations start fresh on the workspace's model. Each one's first message
carries what setup decided, as data in its context (`setup_decided`): the setup plan in short, what it starts with, its
bundles and apps, what the person said of the business by the catalog's answers and in their words, whether it came
from the interview or the form, and the day it was saved. Nothing of the interview's messages comes with it, and a
workspace without a plan starts without it.

A conversation whose model can no longer be called (retired, or its provider gone) answers on the model a new one would
start on, without handing back the reasoning the other model wrote; the log says which. `AI_FALLBACK` stands in only
for a call the conversation's model can't be reached for, and the next is asked of its own model again. A
conversation started before conversations kept their model takes the one it would start on at its next message, and
keeps it.

### The prompt's version

Every model call's usage records the **prompt version** it was asked with (`ai.usage.prompt_version`), beside the
model, so a result can be traced to the instructions and tools that produced it. The version is made from the text
itself, once a process: the first 12 bytes, in hex, of a SHA-256 over the instructions and every tool's name,
description and schema, as JSON with its keys sorted. Each kind of conversation has its own (the interview, and the
assistant with its actions and without), and any change to its instructions or a tool is a new version, with nothing
to bump by hand. The turn's outcome lines in the log (`capped`, `timed_out`, `truncated`, `empty_reply`) carry it too.

### Who's asking

Each message tells the model who's asking and their role, as context kept with it, never as instructions. The tools answer by role,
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

How far along an app is, its `status`, is one of three stages: `planned` (designed, not built, never installed),
`in-development` (its services and pages work once installed, with more to come) or `available` (finished)
([how far along an app is](../product/core-and-apps.md#how-far-along-an-app-is)). An app is past planned once it has
real services and pages: today Contacts, Customers, Catalog, Agreements, Scheduling, Pipeline and Field service, and
the core's API, Apps, MCP and agents, Webhooks, Connectors, Sync, Import and export, Custom objects and the
Marketplace, are in development; nothing is available yet. A recommended bundle installs only its apps past planned.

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
cost at the providers' published prices, plus 40%, past the free allowance, on the model the workspace's owners chose
or its plan's default. Every call's usage is recorded with the provider and model that answered and whether it's
metered, and each metered call reaches billing from that table ([what it costs](#what-it-costs)): the assistant's
actions in the workspace now, and any later AI work (workflows' AI steps, an agent acting on records) the same way.

**Cost comes from the registry's prices**, kept as data: each kind of token at its price, the long-context tier where
the prompt is past it, rounded up to a millionth of a dollar. A model without a price (one an installation serves
itself) fails closed for metering: its usage is still recorded, flagged unpriced, and never billed as if it cost
nothing; the log says which model it was.

### What it costs

Every call's usage is shown back, so what AI costs is a number before anyone decides a cap on it. A month is the
calendar's, in UTC, as [billing's](billing.md) is. Costs are model cost at the providers' published prices, before the
pass-through rate.

- **A workspace's owners and admins** see its month on its **AI** settings page, under This month, from
  `GET /workspaces/{workspaceId}/ai-usage-periods/current`: its own work, billable as AI usage, apart from setup and
  help, included free; each model's calls, tokens and cost; and each day's calls and cost. It's read from `ai.usage`
  in the workspace, as every query of a tenant's is. Anyone else in the workspace is refused.
- **The install's operators** with billing see every workspace's month, costing most first, on the console's **AI
  costs** page, from `GET /operator/ai-costs`, and one workspace's on its page, from
  `GET /operator/workspaces/{workspaceId}/ai-usage-periods/current`: calls and costs, metered and not, never tokens or
  a conversation. Each read is in the operator log.
- **The ranking reads an aggregate**, `ai.monthly_costs`: each workspace's calls and cost a month, metered and not,
  and how many calls had no price. It's global, holding nothing but those numbers and the workspace's ID, and kept by
  triggers on `ai.usage` in the statement that records or deletes a call, so it never drifts from the usage, and a
  deleted workspace's purge empties it as it empties the usage. It's the aggregate the service publishes for a report
  across workspaces ([operators](operators.md#the-api)); nothing reads across workspaces' own rows.

**Metered work is billed** through [billing's ledger](billing.md#the-usage-ledger) as what it used, never what it
cost: each call that's metered, priced and cost something is recorded as one event a kind of token it used (input,
output, cache read, cache write), under billing's AI meters (`ai_input_tokens` and the rest), its quantity the tokens,
its model a dimension (`provider:id`, as the registry names it), and, where its prompt was past its model's
long-context threshold, that too (`context: long`). Each event's identifier is the call's ID. Billing prices the tokens
when it works a month out, at the registry's prices then, which it asks this service for through its client
(`POST /model-prices`, internal), into the catalog's `ai` meter, so the workspace's month on its Billing page includes
them at the same model cost this page shows. A trigger on `ai.usage` queues a job for the call (`ai.usage_metering`,
in the service's own queue) in the statement that records it, so no path records a billable call without it. The job
sends the call's events through billing's client and marks it billed (`ai.usage.billed_at`) once billing has taken
them all; while billing is out of reach, or refuses it, the job waits and tries again, longer the older the call, up
to an hour, and never gives up. A retry is the same events, which the ledger counts once each. The turn never waits on
billing. Setup and help, and a call with no price, are never sent.

## The panel

Owners turn the assistant on or off, and choose the model for the workspace's metered work, on its **AI** settings
page, which shows the setup model, the plan's default and the model in use; everyone else sees which they are. Owners
and admins also see [what it costs](#what-it-costs) this month.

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
⌘ or Ctrl with Enter (or a click) opens a page or record in a new tab, and Escape (Cancel, on a phone) closes it, focus
going back to what opened it. A footer says the keys. It's the design system's search dialog (`@harbinger/ui`'s
`search-dialog` and `search-command`), the docs' search's too, so the two look alike: each row is its icon, its name,
and a line under it saying where it sits and what it's for ("Settings · Tell other systems when something happens
here"). Its rows, in groups each named for screen readers (`web/app/lib/palette.ts`):

| Group   | What                                                                                                                                                                                                                                                                                                     |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Recents | The pages this person opened lately in the workspace, newest first.                                                                                                                                                                                                                                      |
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

- **The providers**, each against a stand-in for its API: the request it sends for each role's model (thinking,
  effort, the server's fallback, caching, strict tools, as the model supports them), the stream or whole reply it
  reads, and its reply handed back whole.
- **Conformance**: the same scripted conversations (a reply, tool calls, a cut-off, a refusal, a provider that's down,
  the interview through to a confirmed plan) run against every provider through its stand-in, and must come out the
  same: what's stored, what's proposed, what's costed.
- **The model** is someone else's, so conversations run against `ai.Scripted`, a provider that plays a script: tool
  calls, text, a refusal, a provider that's down.
- **The registry**, without a network: well formed, defaults callable, configured models known, no model ID in code
  outside it; and the boot checks, the fallback, unpriced usage, the owners' choice and the daily lifecycle job.
- **Two tenants** on every conversation test, and two people in one: another's is 404.
- **Recommendations**: interview answers in, expected bundles out, for the form and for the interview (scripted).
- **The web app**: the stream's parser and the chat's state, the AI settings page, and the panel and the overview in
  a browser, with the accessibility checks ([accessibility](accessibility.md)).

### Evaluating recommendations

The tests never call a live model, so they can't say whether a model interviews well. The evaluation does, when it's
asked for: `make eval-ai`, with the `AI_*` settings of the model to evaluate in the environment and the test database
up. It runs the onboarding interview, through the whole platform, for a set of personas (`cmd/harbinger/eval_ai_test.go`),
each a business described by what it does, with the bundles that fit it. Each persona says what it does, then, for as
long as the assistant asks, that that's everything, until the assistant proposes a plan or six messages pass.

Each interview is scored by how alike the proposal's bundles are to the persona's (what they share over everything in
either), and checked for using its tools as it must, each failure a violation:

- **A plan proposed**, within six messages.
- **Nothing saved before it's confirmed**: the workspace has no setup plan until the persona confirms the proposal,
  and then the one proposed.
- **Nothing invented**: every bundle and app in the proposal is in the official catalog.

The bar is a mean score of 0.75 with no violations. CI runs the evaluation's own test against a scripted model, never
a live one. **If the setup role's model falls below the bar, the setup role moves up** to `standard`
(`AI_SETUP_ROLE=standard`): configuration alone, nothing in the code changes. Run it again whenever the setup role's
model, the interview's instructions, the tools or the catalog change.

## Next: the workspace's own providers

Today the installation chooses the providers, and a workspace chooses among the models they offer. Next, a workspace
chooses its own, sketched here and not built:

- **Bring your own key.** A workspace's owners add a provider (`anthropic` or `openai-compatible`, with its address)
  and its key, sealed like every secret the workspace keeps, never shown again, checked only by a test call. Its
  models join the workspace's options, from the same registry, and its usage is recorded, not billed: the workspace
  pays the provider directly.
- **Allowed providers.** The policy says which providers the workspace's AI may use, the installation's included or
  not, so a business with an agreement elsewhere keeps everything there.
- **What stays the installation's.** The onboarding interview keeps running on the setup model, free; the registry,
  its checks and the lifecycle are the same for a workspace's own models.
- **The web app**: the stream's parser and the chat's state; the palette's pages by role and plan, its matching,
  grouping and Ask AI's state, its shortcut and recents; the overview's setup steps; and the panel, the palette and
  the overview in a browser, with the accessibility checks ([accessibility](accessibility.md)): axe with the palette
  open, and the palette by keyboard, through to Ask AI sending its question.

## Decided, and when to revisit

- **Two providers.** Anthropic's, native through its SDK, and the OpenAI-compatible API, for gateways and an
  installation's own models. Another native provider is added when the compatible API can't carry what it does.
- **The setup role is the installation's.** The onboarding interview runs on one model for every workspace, free;
  revisit with the evaluation, by moving the role, never per workspace.
- **One model per conversation.** A conversation keeps the model it started on, and setup hands the workspace's
  conversations a summary of what it decided rather than its transcript. Revisit if a conversation ever needs to move
  to another model partway, which would start it afresh from a summary the same way.
- **Two general tools, bounded by the actions.** `find_actions` and `call_action` reach every operation the person
  may call, bounded by their permissions, the token's scopes and their approval of every write
  ([general tools](#general-tools-bounded-by-the-actions)). Revisit if the evaluation shows the model choosing actions
  badly among many, which would narrow what `find_actions` returns, never the boundary.
- **Length is the instructions' and the effort's.** `max_tokens` stays high, a backstop against a runaway
  ([how long a reply is](#how-long-a-reply-is)). Revisit if replies run long, by the instructions or the effort, never
  by a limit that cuts them off.
- **Conversations are private.** Revisit if a workspace needs to see its members' conversations for compliance; it
  would be the workspace's policy, said to its members first.
- **No tool acts without asking.** Revisit with the policy's per-tool approvals, once there are tools worth trusting
  that far.
- **Setup and help aren't metered.** Revisit if the rate limits don't hold the cost, never by charging for help.
