# ai

Models, the assistant's conversations, what they use, and each workspace's AI policy. Off unless the installation has
a model provider (`AI_PROVIDER`): then nothing is sent anywhere, and the policy says the assistant isn't available. How
the assistant works, and why: [The assistant](../../docs/engineering/assistant.md).

- **The provider** is an interface, `Provider` (`provider.go`): a request in (the instructions, what's true of this
  request, the conversation, the tools), the reply's text streamed out, then the whole turn, with its tool calls and
  what it used. `anthropic.go` is Anthropic's, on its official Go SDK, tested against a stand-in for its API;
  `scripted.go` plays a script, the tests' stand-in for a model.
- **Its tables** (`migrations/`), each the tenant's under forced row-level security: `ai.policies`, one row a
  workspace whose owners changed its policy (without one, the assistant is on); `ai.conversations` and `ai.messages`,
  each conversation its person's alone, which every query holds to by naming them; `ai.usage`, what each model call
  used; `ai.proposals`, the changes a tool proposed, each decided once by its person; `ai.limits`, the limits on
  asking; and `ai.idempotency_keys`.
- **Its operations**: the policy (`ai.go`), `GET /workspaces/{workspaceId}/ai-policy` for any member and `PUT` for its
  owners; the conversations (`conversations.go`), started, listed, read and deleted by their person; and a message
  (`turn.go`), `POST .../conversations/{conversationId}/messages`, whose reply is a stream of server-sent events; and
  a proposal's decision (`proposals.go`), `POST .../proposals/{proposalId}/decisions`, which carries a confirmed one
  out, as the person, through the service that owns it.
- **A turn** (`turn.go`) asks the model, runs the tools it asks for (`tools.go`), each input checked against its schema
  and each answering by the person's role, and asks again, up to `MaxSteps` times. The instructions are
  `instructions.go`'s, the onboarding interview's after them in its conversations; who's asking is the request's
  context, as data.
- **Its limits** (`limits.go`): `MessagesPerPerson` an hour and `MessagesPerWorkspace` a day; past either, 429.
- **What it calls**: the tenants service, through its client, for what's set up in a workspace (`Setups`); and the
  apps service, through its client, for the official catalog, its recommendation, and the workspace's setup plan,
  read and saved as the person (`SetupPlans`).
- **What changes** it records to the security log: `workspace.assistant.turned_on` and `.turned_off`.
