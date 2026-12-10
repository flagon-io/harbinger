---
title: Compliance's foundation
description: >-
  The jurisdiction rules engine and its dataset, how the rules are kept current, and the invariants every app,
  workflow and agent is held to.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Every business on Harbinger is compliant by default ([compliance by default](../product/universal-capabilities.md#compliance-by-default)).
This page is how that's built: what the law asks, as data; the engine that answers from it; and the process that keeps
it current. It's not legal advice: the rules say what the law asks as of a date, and whether a law applies to a
business is the business's to decide.

## The invariants

Each is enforced by a test, named beside it, so none holds by habit alone.

| Invariant                                                                                                           | Enforced by                                                          |
| ------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| Every rule has a source (a citation and a URL), the day it takes effect, and the day it was last checked.           | `Load` refuses the dataset; `TestEveryRuleHasASourceAndADate`        |
| A rule is effective-dated: it decides only while in force, and two versions of one rule are never in force at once. | `Load`; `TestRulesAreEffectiveDated`, `TestLoadRefusesWhatIsntSound` |
| A rule past its review fails CI, and so blocks a release.                                                           | `TestNothingPastReview`                                              |
| A workspace may tighten a default, never loosen it.                                                                 | `TestWorkspacesOnlyTighten`                                          |
| A question the rules can't answer is refused, never guessed: an unknown channel, purpose or time zone.              | `TestContactFailsClosed`                                             |
| A dataset with one unsound row isn't used at all.                                                                   | `TestLoadRefusesWhatIsntSound`                                       |

There's no way around them: no flag, role or setting skips a rule, and Harbinger's own apps reach the engine through
the same chokepoints a third party's do (the contact gate, in wave 1), never directly.

## The jurisdiction rules engine

`internal/jurisdiction` answers, from a place and a time:

| Question                                                             | Call         | How rules combine                                                               |
| -------------------------------------------------------------------- | ------------ | ------------------------------------------------------------------------------- |
| May this person be contacted by this channel, for this purpose, now? | `Contact`    | Windows intersect, the fewest attempts bind, the highest consent is required    |
| How soon must a revocation be honored, and how far does it reach?    | `Revocation` | The fewest business days; a marketing revocation revoking all, if any rule says |
| What must this message, call, conversation or page carry?            | `Notices`    | Every notice of every rule                                                      |
| How long must this kind of record be kept?                           | `Retention`  | The longest minimum, each counted from its own event                            |

Every answer lists the rules it used, by ID and version (`Applied`), so a decision's record says what decided it and
can be explained later.

- **Contact rules apply everywhere.** One message must be lawful wherever its recipient is, so every contact rule is
  `everywhere: true`, which `Load` enforces. Florida's, Maryland's and Oklahoma's 8 p.m. make the window 8 a.m. to
  8 p.m. for every recipient, and their three attempts in 24 hours the cap, across every number and sender of the
  workspace. A window is the recipient's local time, so a contact question without a time zone is refused.
- **Held, not dropped.** A contact refused for a window or attempts says when it would be allowed (`NotBefore`); the
  message waits until then and is asked about again. One refused for consent has no such time.
- **The rest apply by place.** A public page's notices depend on where its visitor is, beside Harbinger's own defaults,
  which apply everywhere. An unknown place is everywhere: every rule applies, strictest-wins.
- **A workspace's own limits** (`ContactQuery.Tighter`: windows, attempt caps) pass through the same combination as
  the rules. A narrower window binds; a wider one changes nothing. A window that can't be read closes, never opens.
  Informational messages have no window in the law, and a workspace's own window applies to them.

## The dataset

The rules are an open dataset in this repository, `internal/jurisdiction/rules/`, a file a family, embedded in every
release, the same for self-hosted installations and Harbinger Cloud.

| Family      | What it holds                                                                       |
| ----------- | ----------------------------------------------------------------------------------- |
| `contact`   | Windows, attempt caps, the consent each channel and purpose needs, and revocations  |
| `notice`    | What a marketing email or text, a call, an AI conversation or a public page carries |
| `retention` | The least time a kind of record is kept, by place                                   |

Each family has an owner and a review period (three months). Each row is a rule at one version:

```json
{
  "id": "us-fl.calling_hours",
  "version": 1,
  "jurisdiction": "US-FL",
  "everywhere": true,
  "effective_from": "2021-07-01",
  "scope": { "channels": ["sms", "voice", "voice_artificial"], "purposes": ["marketing"] },
  "kind": "window",
  "value": { "start": "08:00", "end": "20:00" },
  "source": { "citation": "Fla. Stat. 501.616(6)(a)", "title": "…", "url": "https://…" },
  "checked": "2026-12-10"
}
```

- **The jurisdiction** is `*` (Harbinger's own default, stricter than the law, citing what it rests on), `EU`, a country
  (ISO 3166-1, `US`) or a subdivision (ISO 3166-2, `US-FL`).
- **The kind** fixes the value's shape: `window`, `attempts`, `consent`, `revocation`, `notice` or `minimum`. A new
  kind of condition is a code change; a new value for an existing one, or a new place, is a row.
- **Words a domain owns are data.** Retention's record kinds (`payroll`, `contact_opt_out`) and the events minimums
  count from are names in the rows, never in the code: an app adds its rules without changing the engine.
- **A rule is never edited.** A change is the rule's next version, in force from the day the change is, with the one
  before closed that same day (`effective_until`). `us.revocation` shows it: version 1 from April 11, 2025, version 2,
  FCC 26-67's, from November 25, 2026.
- **Strict loading.** An unknown member, an unknown channel, purpose, surface or notice, a window that ends before it
  starts, a contact rule for one place only, or two versions in force at once fails the whole load. The notice keys a
  rule may require are the ones the code honors (`jurisdiction.NoticeKeys`), so a key is a promise something renders it.

What's seeded, each with its citation in the row: the federal calling window, written consent for marketing by text or
an artificial voice (an AI's included), prior express consent for informational texts, revocation within ten
business days and FCC 26-67's revoke-all for marketing, CAN-SPAM's opt-out; Florida's, Maryland's and Oklahoma's
windows and caps; the EU's and the UK's consent for electronic marketing; CAN-SPAM's and RFC 8058's notices, the
artificial-voice notices, California's bot disclosure and the AI Act's Article 50, the recording announcement;
public pages' notices for the EU, the UK, California and Colorado; and retention minimums for do-not-contact requests
(federal and Virginia's), payroll and time records, employment tax and tax records, and consent's evidence.

## Keeping the rules current

- **A review every three months.** A row is due its family's review period after it was last checked. Past it,
  `TestNothingPastReview` fails CI, which blocks a release; `make rules-check` lists what's due.
- **A month's warning.** The weekly rules review workflow (`.github/workflows/rules-review.yml`) runs
  `internal/jurisdiction/rulesreview` and opens an issue for each rule within 30 days of its review, assigned to its
  family's owner, one open issue per rule.
- **Sources watched.** A rule whose source is a section of the Code of Federal Regulations names it (`source.ecfr`)
  with the amendment it was checked against; the workflow asks the eCFR for the section's latest amendment and opens
  an issue when there's a newer one. A source it can't read fails the run, never reads as unchanged. Statutes and
  other sources are caught by the quarterly review.
- **Reviewing** means reading the source as it stands, then dating the check or adding the rule's next version.
