# ai

Models, the assistant's conversations, what they use, and each workspace's AI policy. Off unless the installation has
a model provider (`AI_PROVIDER`): then nothing is sent anywhere, and the policy says the assistant isn't available. How
the assistant works, and why: [The assistant](../../docs/engineering/assistant.md).

- **The provider** is an interface, `Provider` (`provider.go`): a request in (the instructions, what's true of this
  request, the conversation, the tools), the reply's text streamed out, then the whole turn, with its tool calls and
  what it used. `anthropic.go` is Anthropic's, on its official Go SDK, tested against a stand-in for its API;
  `scripted.go` plays a script, the tests' stand-in for a model.
- **Its table** (`migrations/`): `ai.policies`, one row a workspace (its `tenant_id`) whose owners changed its policy,
  under forced row-level security. A workspace without one has the assistant on.
- **Its operations** (`ai.go`): `GET /workspaces/{workspaceId}/ai-policy`, for any member, and `PUT`, for its owners,
  to turn the assistant on or off.
- **What changes** it records to the security log: `workspace.assistant.turned_on` and `.turned_off`.
