# ai

Models, the assistant's conversations, what they use, and each workspace's AI policy. Off unless the installation has
a model provider (`AI_PROVIDER`): then nothing is sent anywhere, and the policy says the assistant isn't available. How
the assistant works, and why: [The assistant](../../docs/engineering/assistant.md).

- **The providers** implement an interface, `Provider` (`provider.go`): a request in (the model, what it supports, the
  instructions, what's true of this request, the conversation, the tools), the reply's text streamed out, then the
  whole turn, with its tool calls and what it used. `anthropic.go` is Anthropic's, on its official Go SDK;
  `openai.go` is any OpenAI-compatible server's; each declares what it supports (`Supports`), and each is tested
  against a stand-in for its API, the conformance suite running the same conversations through both. `scripted.go`
  plays a script, the tests' stand-in for a model.
- **The models** (`models/`): the registry, one JSON file a provider, with each model's roles, capabilities, prices,
  limits and lifecycle, and the comparison with the providers' own lists (`models/sync`, run weekly by
  `.github/workflows/models.yml`). `routing.go` maps each role to its model and provider, checked at boot, tries the
  fallback when one can't be reached, and costs what a call used from the registry's prices.
- **Its tables** (`migrations/`), each the tenant's under forced row-level security: `ai.policies`, one row a
  workspace whose owners changed its policy (without one, the assistant is on, on the plan's default model);
  `ai.conversations` and `ai.messages`, each conversation its person's alone, which every query holds to by naming
  them, and keeping the model it started on; `ai.usage`, what each model call used, on which provider and model, with
  which prompt version, whether it was priced, and when billing's ledger recorded it;
  `ai.proposals`, the changes a tool proposed, each decided once by its person; `ai.limits`, the limits on asking; and
  `ai.idempotency_keys`. One table is global: `ai.monthly_costs`, each workspace's calls and cost a month, metered and
  not, kept by triggers on `ai.usage` as calls are recorded or deleted, the aggregate the operators' ranking reads, and
  the one place the service reads across workspaces.
- **Its operations**: the policy (`ai.go`), `GET /workspaces/{workspaceId}/ai-policy` for any member and `PUT` for its
  owners, the assistant's switch and the model choice; the conversations (`conversations.go`), started, listed, read
  and deleted by their person; and a message (`turn.go`), `POST .../conversations/{conversationId}/messages`, whose
  reply is a stream of server-sent events; and a proposal's decision (`proposals.go`),
  `POST .../proposals/{proposalId}/decisions`, which carries a confirmed one out, as the person, through the service
  that owns it; and what the workspace's AI used and cost this month (`usage.go`),
  `GET /workspaces/{workspaceId}/ai-usage-periods/current`, for its owners and admins, and for operators with billing,
  `GET /operator/ai-costs`, every workspace's month costing most first, and
  `GET /operator/workspaces/{workspaceId}/ai-usage-periods/current`, one workspace's, calls and costs alone.
- **A turn** (`turn.go`) asks the conversation's own model (the setup role's for the onboarding interview, the
  workspace's for the assistant's, kept for the conversation's whole life), runs the tools it asks for (`tools.go`),
  each input checked against its schema and each answering by the person's role, and asks again, up to `MaxSteps`
  times. The instructions are `instructions.go`'s, the onboarding interview's after them in its conversations, each
  kind versioned by a hash of its instructions and tools; who's asking is the context kept with each of the person's
  messages, as data, and an assistant conversation's first message carries what setup decided.
- **Its limits** (`limits.go`): `MessagesPerPerson` an hour and `MessagesPerWorkspace` a day; past either, 429.
- **Its jobs**: daily, in each workspace whose owners chose a model, the model's lifecycle (`lifecycle.go`): its owners
  told once it's deprecated, and the workspace moved to its plan's default once it's retired; and each metered, priced
  call recorded in billing's ledger as its tokens (`billing.go`), an event a kind, on its model, by a job a trigger on
  `ai.usage` queues with the call, retried until billing answers, then the call marked billed (`billed_at`).
- **Its internal endpoints**, through its client (`client/`): `POST /model-prices`, the registry's price of every model
  that has one, which billing rates the tokens at; and its part of a workspace's export and import.
- **What it calls**: the tenants service, through its client, for what's set up in a workspace (`Setups`), the
  workspace's entitlements, its owners, and its name for the operators (`Workspaces`); the billing service, through
  its client, to record the workspace's AI tokens in its ledger (`Billing`); the apps service, through its client, for the official
  catalog, its recommendation, and the workspace's setup plan, read and saved as the person (`SetupPlans`); and the
  identity service, to email the owners (`Teller`).
- **What changes** it records to the security log: `workspace.assistant.turned_on` and `.turned_off`,
  `workspace.ai_model.chosen`, and `workspace.ai_model.retired`; and to the operator log, what operators read:
  `operator.ai_costs.listed`, a workspace at a time, and `operator.workspace.ai_usage_viewed`.
