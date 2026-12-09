# webhooks

Delivering events to the endpoints a tenant registers: what the outbox records in a change's transaction, sent at least once, signed, retried with backoff.

A stub: hosted by the API (`cmd/harbinger`), with no routes or tables yet. It grows the way
[services/example](../example/README.md) shows.
