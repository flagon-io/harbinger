---
title: Search
description: >-
  How a workspace's records are found by words and by meaning, filtered by permission before ranking: the index's shape
  in Postgres, what's indexed from events, reindexing, retrieval for agents, and when a separate engine would earn its
  place.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: nothing here is built yet. It's search from the foundation, wave 0
([Sequencing](../product/universal-capabilities.md#sequencing)), and it follows
[global search](../product/universal-capabilities.md#global-search),
[text from files](../product/universal-capabilities.md#text-from-files) and
[search by meaning](../product/universal-capabilities.md#search-by-meaning-and-matching). Every rule in
[AGENTS.md](../../AGENTS.md) applies; it stands on [the event spine](events.md), [permissions](permissions.md) and
[the filter language](filters.md).

A person types a name, a number, half an email or "the warehouse lease in Leeds", and gets every record they may see
that matches, across every app, best first. An agent asks the same of the same index, and gets passages to read,
never a record its person couldn't open.

## The decisions

1. **A `search` service keeps a projection**, derived and rebuildable, never a source of truth. It follows the owners'
   change events and reads each changed record's current state through its owner's client
   ([what's indexed](#whats-indexed-and-from-what)).
2. **Postgres first, for words and for meaning.** Full-text and trigram indexes for words; `vector` for meaning; in
   the same tables, so one query combines words, meaning and the filter language
   ([the index's shape](#the-index-in-postgres)).
3. **Filtered by permission before ranking.** The projection carries each record's owner, team and shares, and the
   same restrictive policy as [the record level](permissions.md#the-record-level); restricted fields are never indexed.
   Nothing is ranked, counted or returned that the caller couldn't open ([permission](#filtered-by-permission)).
4. **Hybrid by default.** An exact identifier first; then words and meaning, each fetched under the same filters and
   fused by reciprocal rank ([a query](#a-query)).
5. **Vectors are made outside the transaction.** A handler never calls out: it marks what needs embedding, and a job
   asks `ai` for vectors through the workspace's providers, metered, and writes them only if the text is still
   current ([embedding](#embedding)).
6. **Reindexing is routine.** Every document carries a generation; a rebuild writes the next one from owners' state
   and swaps it in a workspace at a time ([reindexing](#reindexing)).
7. **Agents retrieve through the same index**, as their person, with passages and citations, the text marked as data,
   never instructions ([retrieval for agents](#retrieval-for-agents)).
8. **A separate engine earns its place by a measured trigger,** behind one interface, and the Postgres path stays,
   so a self-hosted install never needs one ([when a separate engine](#when-a-separate-engine-earns-its-place)).

What they cost: search is behind a change by the event spine's lag plus the indexer's (a few seconds); an index of
every workspace's records beside their owners' tables; and embeddings bought from a provider, per workspace, metered.

## What's indexed, and from what

What an object contributes follows from its definition and its fields' types ([objects and fields](objects-and-fields.md)):

| Part          | From                                                                                                                                                                                                             | Weight |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :----: |
| Title         | Its display name                                                                                                                                                                                                 |   A    |
| Identifiers   | Its number, its external IDs, and every `email`, `phone` and `url` field, normalized as their types store them                                                                                                   |   A    |
| Fields        | Every `text`, `select` and `status` field (their labels), a `reference`'s or `member`'s display name, an `address`'s parts                                                                                       |   B    |
| Body          | Its `long_text` and `rich_text` fields, as plain text; its tags' names; its files' names and types                                                                                                               |   C    |
| Passages      | Its comments and notes ([a record's life](records-life.md#search)), and the text extracted from files attached to it ([text from files](../product/universal-capabilities.md#text-from-files)), each as passages |   D    |
| Filter values | Every `filterable` field's value, in its stored form, so [the filter language](filters.md) can compile to the projection                                                                                         |   —    |

Never indexed: a `restricted` field, whoever asks; a `sensitive` field, which is never copied anywhere; anything of a
record in the trash. Numbers, dates, money and the other types that aren't words are filter values, not text.

A workspace will want to keep a field out of search, or out of what's embedded (a field it marks as never used in
ranking): each is a flag on the field's definition, which [objects and fields](objects-and-fields.md#fields) adds
beside `filterable` when search is built; until then every field of an indexed type is indexed.

**From events.** `search` subscribes to every producer's record events
([change events](objects-and-fields.md#change-events): `record.created`, `.updated`, `.deleted`, `.restored`,
`.purged` and `.period_started`), the shares' `record.shared` and `.unshared`
([the record level](permissions.md#the-record-level)), a record's life's `comment.*`, `note.*` and `file.*`, and
`file.text_extracted` once text from files ships, the definitions'
`object.*` and `object.field.*` (a field added, changed or archived), and `workspace.deleted` and `user.deleted`. One subscription per producer, partitioned when one can't keep up
([subscriptions](events.md#subscriptions)).

**State, not payload.** For a changed record, the handler records it as dirty (`search.pending`, keyed by object and
record, with the event's `subject_version`) in the subscription's transaction. A job reads the dirty records' current
state through their owner's client in batches (`GET .../<objects>?ids=`, as the system, internal), and writes each
whole document if its version is newer than the one held. So events that arrive twice or out of order converge on
the latest state, the owner's projection is the one place that knows a record's shape, and a record changed ten
times in a second is read once. A `record.deleted` removes the document in the handler itself, since it needs nothing
read.

**How fresh.** Commit to searchable within 5 seconds at p95, the event spine's lag included. A list a person lands on
after creating a record reads its owner, never search, so it's there at once; a record opened from a result is read
from its owner, so a stale hit can show a title, never a record.

## The index in Postgres

All tenant-owned, row-level security forced, `tenant_id` leading every index.

```sql
CREATE TABLE search.documents (
  tenant_id   uuid NOT NULL,
  object      text NOT NULL,           -- "crm.deal"
  record_id   uuid NOT NULL,
  generation  integer NOT NULL,        -- see reindexing
  version     bigint NOT NULL,         -- the record's subject_version when read
  title       text NOT NULL,
  identifiers text[] NOT NULL,         -- normalized: emails, phones, numbers, external IDs
  names       text NOT NULL,           -- title and short fields, for trigrams
  language    regconfig NOT NULL,      -- the text search configuration of its prose
  words       tsvector NOT NULL,       -- weighted A to D, built from the parts above
  fields      jsonb NOT NULL,          -- filterable values, for the filter language
  owner_id    uuid, team_id uuid,      -- the record level's columns, copied
  updated_at  timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, object, record_id, generation)
);
CREATE INDEX ON search.documents USING gin (tenant_id, words);                -- btree_gin: tenant first
CREATE INDEX ON search.documents USING gin (tenant_id, names gin_trgm_ops);   -- typos, partial names
CREATE INDEX ON search.documents USING gin (tenant_id, identifiers);          -- exact identifiers
CREATE INDEX ON search.documents USING gin (fields jsonb_path_ops);           -- filters' equality

CREATE TABLE search.shares (          -- copied from each owner's record_shares
  tenant_id uuid NOT NULL, object text NOT NULL, record_id uuid NOT NULL,
  user_id uuid, team_id uuid
);

CREATE TABLE search.passages (
  tenant_id   uuid NOT NULL,
  object      text NOT NULL, record_id uuid NOT NULL, generation integer NOT NULL,
  passage     integer NOT NULL,        -- its place: 0 is the record's own text, then each file's passages
  source      text NOT NULL,           -- "record", or a comment's, note's or file version's TypeID
  text        text NOT NULL,           -- what was embedded, for citations
  text_hash   bytea NOT NULL,
  model       text NOT NULL,           -- the embedding model and its version: "provider/model@2026-06"
  embedding   vector,                  -- its dimension is the model's
  PRIMARY KEY (tenant_id, object, record_id, generation, passage, model)
);
```

- **Words.** `words` is a `tsvector` weighted A to D, built in the indexer with the document's `language` for prose
  and `simple` for names and identifiers, which mustn't be stemmed. Queries use `websearch_to_tsquery`, which takes
  what a person types and never raises a syntax error, and rank with `ts_rank_cd` inside the filtered set.
- **Typos and parts.** `names` carries a trigram index (`pg_trgm`), so "Jonh" finds John and "acme" finds Acme
  Holdings. `btree_gin` puts `tenant_id` first in each GIN index, so a query never touches another workspace's
  entries.
- **Identifiers.** An exact email, phone or number, normalized as its type normalizes it, is a lookup in
  `identifiers`, and always ranks first.
- **Meaning.** Each passage's `embedding` is a `vector` of its model's dimension; the column has none, so models of
  different sizes can sit side by side during a change of model. A query compares only one model's vectors, cast to
  its dimension.
- **Passages** are about 300 words, split at paragraph and sentence boundaries with a sentence of overlap: passage 0 is
  the record's own text (title, fields and body together), the rest its comments', notes' and files' text. A record is ranked by its best
  passage.
- **Postgres's extensions**: `pg_trgm`, `btree_gin` and `vector`. Each environment's Postgres must offer them, as must
  a self-hosted install's: the image compose runs moves to one with `vector`, and the first pull request checks the
  managed clusters offer all three.

### Nearest neighbors, per workspace

An approximate index over every workspace's vectors together would find the nearest vectors in the whole install,
then throw away every other workspace's: with a selective filter, it can return too few, or none. So:

- **Exact by default.** A workspace's passages are scanned by `tenant_id` and compared exactly, with permission and
  filters applied first. At up to 100,000 passages of 1,024 dimensions, that's tens of milliseconds, and its recall is
  perfect.
- **An approximate index for a large workspace.** Past 100,000 passages, a workspace gets its own partial HNSW index
  (`... USING hnsw ((embedding::halfvec(1024)) halfvec_cosine_ops) WHERE tenant_id = '…' AND model = '…'`), built
  concurrently by a job running as the owner role (`harbinger search index`), since the app role can't make indexes.
  Its queries set `hnsw.iterative_scan` locally, so permission and filters don't starve the results, and
  `hnsw.ef_search` to 100.
- **Settings are transaction-local** (`SET LOCAL`), as everything behind the pooler is
  ([behind a transaction-mode pooler](events.md#behind-a-transaction-mode-pooler)).

## Filtered by permission

The projection is a second copy of every workspace's records, outside their owners' policies, so isolation is
rebuilt here deliberately, the same way:

- **The tenant**, by the table's tenant policy, as everywhere.
- **The record level**, by the same restrictive policy the owners' tables have
  ([the record level](permissions.md#the-record-level)), in its generic form: `object` is a column, `owner_id` and
  `team_id` are copied, and shares are `search.shares`. `search` is the one service whose transactions carry every
  object's reach in `app.reach`, since its tables hold every object's records.
- **The object level**: an object the caller may not read at all is in none of `app.reach`'s lists, so none of its
  documents pass.
- **The field level**: restricted fields aren't in the projection, so nothing can match, rank, snippet or embed them.
- **Before ranking.** Every condition is inside each query, words and meaning alike, before `LIMIT`: so a count by
  object, a facet, or "3 results in Legal" never discloses what the caller couldn't open.
- **When access changes**, nothing is reindexed for it: the caller's teams and reach are read per query, and a
  record's owner, team and shares are copied from its own events. Who may see a record is decided against the
  projection's copy, seconds behind; opening it asks the owner, which decides again.

## A query

`QUERY /workspaces/{workspaceId}/search` (or the `POST` override, [as lists take it](filters.md#lists-sorting-and-paging)):

```json
{
  "q": "warehouse lease leeds",
  "objects": ["crm.deal", "records.property"],
  "filter": { "field": "stage", "op": "is_not", "value": "lost" },
  "mode": "hybrid",
  "limit": 20
}
```

1. **Exact identifiers.** If `q` normalizes to an email, a phone or a number, its matches come first.
2. **Words.** Up to 100 candidates by `words @@ websearch_to_tsquery(language, q)`, and trigram matches on `names`,
   ranked by `ts_rank_cd` and similarity, under permission and the filter.
3. **Meaning.** `q` embedded by the workspace's model (cached by its hash for an hour), up to 100 passages nearest,
   under the same conditions, a record ranked by its best passage.
4. **Fused** by reciprocal rank (each record's sum of `1 / (60 + rank)` over the lists it's in), the ID breaking ties.
5. **Snippets** for the page shown alone, with the matched words marked, escaped before they reach a page.

- **Modes**: `hybrid` (the default), `words` (no embedding, and the only one when the workspace has AI off, or no
  provider), `meaning`.
- **What it answers**: a bare array of hits, each the object, the record's TypeID, its title, a snippet, the passage
  that matched (`source`), and why (`words`, `meaning`, `identifier`); `Link` to the next page, at most 10 pages deep.
  With `facets: true`, counts by object, in `Facets` beside it, under the same permission.
- **Typing as you go**: `QUERY .../search/suggest`, prefixes on titles and identifiers only, words mode, 8 results,
  the same permission. The app debounces and cancels stale requests.
- **Similar records**: `QUERY .../search/similar` with `{"like": {"object": "...", "id": "..."}, "objects": [...],
"filter": ...}` ranks records of one object against a record of another by meaning under a filter: the primitive
  [matching](../product/universal-capabilities.md#search-by-meaning-and-matching) is built on, an app adding its own
  weights and explanation.

**Quality.** Each query is logged in `search.queries` (its text, filters, how many results, which were opened and at
what position, its latency) for 30 days, as the workspace's personal data, never in product analytics. The
zero-result rate, the share of searches with an open, and the position opened are watched per release; a change to
ranking is scored first against a set of judged queries from the seeded workspaces.

## Embedding

- **Dirty, then embedded.** Writing a document compares each passage's `text_hash` with what's stored; a passage whose
  text changed is marked for embedding (`search.passages.embedding` null) in the same transaction. A job
  (`search.embed`, on `internal/jobs`) takes a workspace's marked passages in batches of 64, asks `ai` for their
  vectors through its client, and writes each only where the `text_hash` is still the one it embedded.
- **The workspace's provider, metered.** `ai` embeds through the workspace's chosen provider, counts the tokens to the
  workspace's meter at its pass-through rate, and refuses when AI is off: then passages stay unembedded and search runs
  in words mode. A self-hosted install brings its own provider or a local model.
- **What leaves.** Only the passage's text goes to the provider, never a restricted field; a workspace that keeps its
  data in a region keeps its embeddings with a provider there.
- **One model at a time, per workspace**, named on each vector. Changing the model embeds every passage again with the
  new one beside the old, and switches the workspace's model when the new is complete; the old vectors are deleted
  then. Never mixed in one query.
- **Erased with the record.** A deleted record's passages go with its document; a purged file version's passages go
  with it.

## Reindexing

- **Generations.** Every document and passage carries its workspace's generation. A rebuild (`harbinger search
reindex --workspace <id> [--object <key>]`, or by the system when an object's fields change) writes the
  next generation from the owners' current state, through the subscription's backfill
  ([starting, replay and backfill](events.md#starting-replay-and-backfill)), while queries read the current one; events
  during the rebuild are applied to both. Then the workspace's generation moves in one statement, and the old
  generation's rows are deleted in pages.
- **Passages carry over.** A rebuilt document whose passage text is unchanged keeps its vector, so a rebuild for a new
  field doesn't buy every embedding again.
- **Reconciled nightly.** A job compares, per workspace and object, the projection's count and a sample of versions
  with the directory in `records` ([objects and records](../product/universal-capabilities.md#objects-and-records)),
  and rebuilds what's drifted, alerting when anything did: drift means a write path that recorded no event.
- **The whole install**, after a change to how documents are built, is a rebuild per workspace, paced.

## Retrieval for agents

An agent (through MCP, or the product's assistant through `ai`) retrieves with the same query, as the principal it
acts for, so it's bounded by [the same permissions](permissions.md#tokens-apps-and-agents).

- **One tool**, `search`, is the search operation marked as a tool ([tools are the operations](apps.md#tools-are-the-operations)):
  hits with passages, each with its citation (object, record, source, and the passage's place), so an answer can link
  what it read.
- **Passages are data.** Each is returned as quoted text with its source, never spliced into instructions; the
  assistant's prompt says text in a record is data, and tool calls stay inside scopes and approvals whatever a passage
  says.
- **A budget.** At most 20 passages and 8,000 words a call; an agent narrows with the filter rather than paging.
- **Fresh enough, checked on use.** An agent that acts on a record reads it from its owner first, through its
  operation, which checks again.
- **Counted.** A tool call is a request, counted as one; embedding the query is metered as any other.

## When a separate engine earns its place

Postgres serves search until one of these is measured, sustained for a week:

- search queries take more than a quarter of the database's CPU at the daily peak, after search moves to a database
  of its own and a read replica of it;
- search's p95 latency passes 300 milliseconds for workspaces of up to a million documents;
- a single workspace passes 10 million passages, where partial approximate indexes stop being cheap to build;
- people need relevance Postgres doesn't give: typo tolerance across prose, synonyms a workspace manages,
  per-language analysis beyond stemming, or learned ranking, and the judged queries show it.

Then a dedicated, open-source search engine goes behind `search`'s one interface (`Index`: write, delete, query,
generations), fed by the same subscription, and Postgres stays the source of truth. The Postgres path stays supported,
so a self-hosted install never has to run one, and nothing is held back for Cloud.

**How far it goes before then.** At 100,000 workspaces averaging 10,000 searchable records, that's a billion documents
and as many passages again for files: around a terabyte with indexes, which is past one database's comfort. Long
before that, `search` moves to a database of its own ([splitting a service out](architecture.md#splitting-a-service-out)),
and workspaces are spread over cells; each cell's search is then a fraction of it.

## The API

| Operation                                        | Who                                               |
| ------------------------------------------------ | ------------------------------------------------- |
| `QUERY /workspaces/{workspaceId}/search`         | Any member, as their access allows; `search:read` |
| `QUERY /workspaces/{workspaceId}/search/suggest` | The same                                          |
| `QUERY /workspaces/{workspaceId}/search/similar` | The same                                          |
| `GET /workspaces/{workspaceId}/search/status`    | Owners and admins: lag, generation, model, counts |
| `POST /workspaces/{workspaceId}/search/reindex`  | Owners: a rebuild, at most one a day              |

Saved views are `search`'s too ([saved views](filters.md#saved-views)).

## Proof

Every test against real Postgres through the pooler, with two workspaces.

| Test                        | Shows                                                                                                                                                       |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Two workspaces              | A query, a suggestion, a facet and a similar-records query in one never return, count or rank the other's.                                                  |
| The record level            | For own, team, all and shares: hits and facet counts are exactly what the caller can open, in words, meaning and hybrid modes.                              |
| Restricted fields           | A restricted field's value matches nothing, is in no snippet, and was never sent to the embedding provider.                                                 |
| Converges                   | Events duplicated, reordered and replayed: the projection ends at each record's latest version.                                                             |
| Erasure                     | Deleted, purged and erased records, and a deleted workspace, are gone from documents, passages and query logs within the lag.                               |
| Rebuild                     | A rebuild under writes swaps generations with no query seeing a half-built one, and keeps unchanged passages' vectors.                                      |
| A change of model           | Queries use one model throughout; the switch happens only when the new is complete.                                                                         |
| Exact and approximate agree | For a workspace past the threshold, the approximate index's results under a selective filter are within the recall target (0.95 at 20) of the exact scan's. |
| Agents                      | The tool's passages are only from records the principal may open, within its budget.                                                                        |
| Relevance                   | Judged queries on the seeded workspaces: no change ships that lowers nDCG at 10.                                                                            |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design search`: this page.
2. `feat(search)`: the service, its tables and policies, `pg_trgm`, `btree_gin` and `vector` checked in every
   environment and compose's image moved to one with `vector`; documents from record events, read from owners' state;
   words and identifiers; `QUERY .../search` and suggest, under the record level.
3. `feat(search)`: the filter language compiled to the projection, facets, and the query log with its metrics.
4. `feat(search)`: generations, reindexing, the nightly reconciliation, and `harbinger search`.
5. `feat(search)`: passages and embedding through `ai`, hybrid queries, similar records, and the change of model.
6. `feat(search)`: files' text as passages, with `files`' events.
7. `feat(search)`: per-workspace approximate indexes, the owner-role job, and the recall test.
8. `feat(mcp)`: the search tool for agents, with passages and citations.
9. `feat(app)`: search across objects in the command palette's Records ([the command palette](assistant.md#the-command-palette)), with suggestions, in place of its list operations' filters.

## Decided, and when to revisit

| Question                             | Decision                                                                       | Revisit when                                                                                  |
| ------------------------------------ | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------- |
| Postgres or a search engine?         | Postgres, behind an interface.                                                 | Any trigger in [when a separate engine](#when-a-separate-engine-earns-its-place).             |
| Index from events, or from state?    | Events say what changed; the indexer reads current state from the owner.       | Owners' reads under rebuilds measurably load them: then fuller payloads for indexable events. |
| Nearest neighbors across workspaces? | Never: exact per workspace, a partial approximate index past 100,000 passages. | Exact scans pass 100 milliseconds at p95 below the threshold.                                 |
| Who embeds?                          | `ai`, through the workspace's provider, metered; words alone when AI is off.   | A local model is good enough to run by default.                                               |
| How fresh?                           | 5 seconds at p95; lists and records read their owners.                         | People expect a record in search the moment it's saved.                                       |
| How long query logs are kept?        | 30 days, the workspace's personal data.                                        | Quality work needs longer, aggregated.                                                        |

## What we follow

From the playbook, read on 2026-12-10: Postgres full-text and trigrams first, named text search configurations, prose
stemmed and names not, exact identifiers first; the index as a derived copy fed by the outbox, rebuilt from current
state with a version, deletes and erasures propagated, rebuilt routinely and reconciled; permission and tenant filters
inside the query before ranking and counts, rechecked on open; vectors with their model, filtered inside the scan;
hybrid search fused by reciprocal rank; and quality measured from real queries and judged sets.
