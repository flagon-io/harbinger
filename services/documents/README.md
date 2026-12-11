# documents

Documents made from a template and its data, as PDFs a person keeps: a quote as it was shown and as it was signed, and
in time invoices, statements and agreements. A caller hands over the document, drawn in our document model, with the
data it was drawn from; documents sets it as a PDF that's archival and accessible at once (PDF/A-2a and PDF/UA-1), keeps
it in Files write-once, and records what was rendered. Part of the core, hosted by the API (`cmd/harbinger`). The
design it begins is [Forms, the portal and documents](../../docs/engineering/forms-portal-documents.md#documents-from-templates).

| What                                            | Where                                                             |
| ----------------------------------------------- | ----------------------------------------------------------------- |
| The service and the clients it calls            | [`documents.go`](documents.go)                                    |
| Rendering and keeping a document                | [`render.go`](render.go)                                          |
| The client, and the document model              | [`client`](client/client.go)                                      |
| The typesetter: its settings, its runs, its pin | [`typeset`](typeset/typeset.go), checking the model in `check.go` |
| The layout every document is set with           | [`typeset/layout.typ`](typeset/layout.typ)                        |
| Putting the typesetter in a directory           | [`scripts/typesetter.sh`](../../scripts/typesetter.sh)            |
| Tables, under forced row-level security         | [`migrations/`](migrations/)                                      |
| The real typesetter, for tests                  | [`typeset/typesettest`](typeset/typesettest/typesettest.go)       |

It has no public operations yet: other services render through its client, and a document is read as the file it's
kept as, through Files.

## Rendering a document

`documentsclient.Render` (the internal `/document-renders`) takes the workspace, an ID the caller made (a `doc_`
TypeID), the file's name, the template that drew it (the caller's key, `quotes.quote`, and its version), the data it was
drawn from as JSON, the document, and the records it's about, its subject first. Documents checks the document, sets
it, keeps the PDF through Files' client (`filesclient.Keep`) at the document's own UUID (`file_...`), write-once,
attached to each record, checks Files kept the bytes it set, and records it. The answer is the document's ID, its file
and version, the PDF's SHA-256 and size, the data's SHA-256, and what set it.

The same render again answers the same document without setting it again; another at its ID is 409 (`ErrTaken`). A
document the model doesn't hold, or with text its fonts can't set, is 422 (`ErrInvalid`), and its log says which,
never what the text was. With no typesetter, or no files kept, it's 503 (`ErrUnavailable`), and the caller tries later.

What's recorded, in `documents.documents`, written once (a trigger refuses any change) and only removed with its
workspace: the template's key and version, the data byte for byte and its SHA-256 (so the document can be explained
later, never rendered again and called the same), the subject, what set it (`typeset.Renderer`: the typesetter, its
fonts and the layout, by version), its date, and the file, its version, its SHA-256 and size
([generated documents](https://www.syntaqx.com/docs/building-blocks/generated-documents#what-was-sent-is-what-you-keep)).

## The document model

A document is what it says, never how a typesetter is told to say it: a title, a language (BCP 47), a date, a paper
size (A4 or US Letter), a footer beside each page's number, and blocks: headings (three levels), paragraphs (normal,
strong or small), facts (labels and values), tables (columns, each aligned to the start or the end, rows, and a foot
for totals), images (a PNG and the text that says what it shows) and page breaks. Every value is text, read by the
layout as data (`document.json`), never as markup, so nothing a business or its customer typed can change how a
document is set. `typeset.Check` holds each kind to its fields and the limits in the client (`MaxBlocks`, `MaxText`,
`MaxRows`, `MaxImage` and the rest), and refuses what a reader couldn't read: no title, an image with nothing saying
what it shows.

A caller draws its own documents in the model, its template in Go, versioned by the caller: Quotes' is
[`document.go`](../quotes/document.go). Templates a workspace writes, kept in `objects` and drawn into the same model,
come next ([templates](../../docs/engineering/forms-portal-documents.md#templates)).

## The typesetter

Documents are set by [Typst](https://typst.app), an open-source typesetter (Apache-2.0), with the layout in
[`typeset/layout.typ`](typeset/layout.typ), in Go Noto Kurrent, Noto's fonts for the scripts written today (CJK's
core set included) merged into one family (SIL Open Font License). The playbook's default for documents kept as
records is a typesetter with explicit PDF/A and PDF/UA profiles, and Typst is the one of those that's a single static
binary, writes tagged PDF by default, and is deterministic
([choosing a renderer](https://www.syntaqx.com/docs/building-blocks/generated-documents#choosing-a-renderer)):

- **Archival and accessible:** every PDF meets PDF/A-2a and PDF/UA-1 together: tagged, its fonts embedded, its title
  and language declared, every image described. Typst refuses to write one that doesn't, so a PDF that isn't is never
  kept.
- **Deterministic:** the same document, dated the same, set by the same pin, is the same bytes, on every machine (the
  same bytes on Linux and Windows), so a document's hash means something. The pin (`typeset.Pin`) names Typst's version
  and the fonts'; a typesetter pinned otherwise stops the API rather than set other bytes.
- **Its own process, bounded:** each document is set by a run of its own, in a directory of its own that's removed
  after: a few at a time per machine (`typesetSlots`), 30 seconds at most, its address space capped at 2 GiB on Linux,
  an environment with nothing of the API's in it (no secrets), no fonts but the pinned ones, no file outside its
  directory, and no packages, so nothing is ever fetched.
- **In the API's image:** Typst's static (musl) build needs nothing distroless lacks, so it ships beside the API's
  binary at `/usr/share/harbinger/typesetter`, put there by [`scripts/typesetter.sh`](../../scripts/typesetter.sh),
  which pins and checks every download's SHA-256. Locally and in the tests it's `bin/typesetter`, which `make dev` and
  the Go tests fill (`make typesetter`).

`DOCUMENTS_TYPESETTER` names the directory, or `none`: required outside local, none included; locally, unset is
`bin/typesetter`, or none before it's there. A document test without the typesetter is skipped locally and fails in CI.

Text in a script the fonts don't cover (an ancient one, or a rare CJK character outside the core set) can't be set,
and PDF/A won't draw what it can't show: the render is refused, and its caller keeps what it has.

## Not built yet

- **Sealing.** A completed document sealed with the install's document-sealing key and a trusted timestamp (PAdES), so
  any PDF reader shows it hasn't changed ([the completed document](../../docs/engineering/forms-portal-documents.md#the-completed-document)).
- **Templates a workspace writes,** in `objects`, drawn into the model, with merge fields and restricted fields
  ([templates](../../docs/engineering/forms-portal-documents.md#templates)).
- **Envelopes and signing,** our own and a provider's through the signing provider contract, as a connector kind
  ([electronic signatures](../../docs/engineering/forms-portal-documents.md#electronic-signatures)).
- **Reading documents:** a record's documents, and the operations to make one, on the public API.
- **Its data inside the PDF:** PDF/A-3 can carry the data a document was drawn from beside its pages.
- **Validation in CI** with an independent PDF/A and PDF/UA validator, beyond Typst's own refusal to write one that
  isn't.
