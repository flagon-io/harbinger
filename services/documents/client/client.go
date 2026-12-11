// Package client is the documents service's client, for every service that makes a document a person keeps: a quote
// as it was shown and as it was signed, and in time an invoice or a statement. A caller hands over the document,
// drawn in our document model, with the data it was drawn from; documents renders it to a PDF/A, keeps the PDF in
// Files write-once, and records what was rendered. Over HTTP (internal/rpc), in process or remote.
package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/flagon-io/harbinger/internal/rpc"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// RenderPath is the endpoint rendering a document and keeping it: Render in; Rendered out, 200.
const RenderPath = "/document-renders"

// ContentType is every rendered document's type: a PDF, archival (PDF/A-2a) and accessible (PDF/UA-1).
const ContentType = "application/pdf"

// The limits of one document, so one render can't take the machine.
const (
	// MaxData is the most bytes of data a document records as rendered.
	MaxData = 1 << 20
	// MaxBlocks is the most blocks a document has.
	MaxBlocks = 2000
	// MaxText is the most characters one piece of text holds.
	MaxText = 20000
	// MaxRows is the most rows a table has.
	MaxRows = 2000
	// MaxColumns is the most columns a table has.
	MaxColumns = 12
	// MaxImage is the largest image, in bytes.
	MaxImage = 1 << 20
	// MaxImages is the most images a document has.
	MaxImages = 8
)

// Render is a document to render and keep. Its ID is the caller's, made once and sent again on a retry: the same
// render again is the same document, and another at that ID is ErrTaken. Its PDF is kept in Files at the same UUID,
// as a file (typeid.FileID(ID.UUID())), attached to each of Records, the caller's own, the subject first.
type Render struct {
	Workspace typeid.WorkspaceID `json:"workspace_id"`
	ID        typeid.DocumentID  `json:"id"`
	// Name is the kept file's name, without ".pdf", which is added.
	Name string `json:"name"`
	// Template is what drew the document from its data: the caller's template, by key and version.
	Template Template `json:"template"`
	// Data is what the template drew it from, as JSON, kept byte for byte with its SHA-256: so the document can be
	// explained later, never rendered again and called the same.
	Data []byte `json:"data"`
	// Document is the document itself, in our document model.
	Document Document `json:"document"`
	// Records are the records it's about and attached to: the first is its subject.
	Records []Record `json:"records"`
}

// Template names what drew a document: the caller's own key ("quotes.quote") and version.
type Template struct {
	Key     string `json:"key"`
	Version string `json:"version"`
}

// Record is a record a document is about: its object's key and its ID, a TypeID.
type Record struct {
	Object string `json:"object"`
	ID     string `json:"record_id"`
}

// Document is a document in our document model: what it says, never how a typesetter is told to say it. Every value
// is text, set as it's given: nothing in it is ever read as markup.
type Document struct {
	// Title is the PDF's title, which a reader shows and a screen reader reads first.
	Title string `json:"title"`
	// Language is what it's written in, BCP 47: "en", "en-US".
	Language string `json:"language"`
	// Date is when it's dated: the PDF's creation date. The same document with the same date is the same bytes.
	Date time.Time `json:"date"`
	// Paper is its page size: PaperA4 or PaperLetter.
	Paper string `json:"paper"`
	// Footer is printed at the foot of every page, beside its number.
	Footer string `json:"footer"`
	// Blocks are what it says, in order.
	Blocks []Block `json:"blocks"`
}

// The page sizes.
const (
	PaperA4     = "a4"
	PaperLetter = "us-letter"
)

// The kinds of block.
const (
	// KindHeading is a heading: Level 1 to 3, and Text.
	KindHeading = "heading"
	// KindParagraph is a paragraph of Text, in its Style.
	KindParagraph = "paragraph"
	// KindFacts is pairs of a label and a value: a quote's number, a date.
	KindFacts = "facts"
	// KindTable is a table: its Columns, its Rows, and its Foot (totals).
	KindTable = "table"
	// KindImage is an image: a PNG, with the text that says what it shows.
	KindImage = "image"
	// KindPageBreak starts a new page.
	KindPageBreak = "page_break"
)

// The styles of a paragraph.
const (
	// StyleNormal is a paragraph as it is.
	StyleNormal = ""
	// StyleStrong is a paragraph in bold.
	StyleStrong = "strong"
	// StyleSmall is a paragraph in small print.
	StyleSmall = "small"
)

// Block is one block of a document. Which fields it uses is its Kind's.
type Block struct {
	Kind    string     `json:"kind"`
	Level   int        `json:"level,omitzero"`
	Text    string     `json:"text,omitzero"`
	Style   string     `json:"style,omitzero"`
	Facts   []Fact     `json:"facts,omitzero"`
	Columns []Column   `json:"columns,omitzero"`
	Rows    [][]string `json:"rows,omitzero"`
	Foot    [][]string `json:"foot,omitzero"`
	Image   *Image     `json:"image,omitzero"`
}

// Fact is a label and its value.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Column is a table's column: its header, and which side its cells align to.
type Column struct {
	Label string `json:"label"`
	// End aligns its cells to the end of the line: numbers, amounts.
	End bool `json:"end,omitzero"`
}

// Image is a PNG, and the text that says what it shows, which a screen reader reads in its place.
type Image struct {
	PNG []byte `json:"png"`
	Alt string `json:"alt"`
	// Width is how wide it's drawn, in millimetres: 10 to 170.
	Width int `json:"width"`
}

// Heading is a heading block.
func Heading(level int, text string) Block { return Block{Kind: KindHeading, Level: level, Text: text} }

// Paragraph is a paragraph block, in style.
func Paragraph(style, text string) Block { return Block{Kind: KindParagraph, Style: style, Text: text} }

// Rendered is a rendered document: its ID, the file its PDF is kept as and that file's one version, the PDF's
// SHA-256 and size, and the SHA-256 of the data it was rendered from, each in hex, as documents recorded them.
type Rendered struct {
	ID          typeid.DocumentID    `json:"id"`
	File        typeid.FileID        `json:"file_id"`
	FileVersion typeid.FileVersionID `json:"file_version_id"`
	SHA256      string               `json:"sha256"`
	Size        int64                `json:"size"`
	DataSHA256  string               `json:"data_sha256"`
	// Renderer is what drew it: the typesetter's version and the layout's.
	Renderer string `json:"renderer"`
}

// The answers to Render that trying again at once won't change.
var (
	// ErrUnavailable is an install that can't render or keep a document yet: it has no typesetter, or keeps no
	// files. Trying again later may find them.
	ErrUnavailable = errors.New("documents: this install can't render or keep documents yet")
	// ErrTaken is a render at an ID that holds another document.
	ErrTaken = errors.New("documents: that document ID holds another document")
	// ErrInvalid is a document the model can't hold, or text its fonts can't set: documents' log says which.
	ErrInvalid = errors.New("documents: the document can't be rendered")
)

// renderTimeout is how long one attempt at a render may take: the typesetter's run, and keeping its PDF in Files.
const renderTimeout = 60 * time.Second

// Client is the client.
type Client struct{ rpc *rpc.Client }

// New returns the client, calling through c: rpc.InProcess with the service's internal handler, or rpc.Remote with
// DOCUMENTS_URL.
func New(c *rpc.Client) *Client { return &Client{rpc: c} }

// Render renders r to a PDF, keeps it in Files write-once, attached to r's records, and records what was rendered.
func (c *Client) Render(ctx context.Context, r Render) (Rendered, error) {
	var out Rendered
	status, err := c.rpc.Post(rpc.WithAttemptTimeout(ctx, renderTimeout), RenderPath, r, &out)
	switch {
	case err != nil:
		return out, err
	case status == http.StatusServiceUnavailable:
		return out, ErrUnavailable
	case status == http.StatusConflict:
		return out, ErrTaken
	case status == http.StatusUnprocessableEntity:
		return out, ErrInvalid
	case status != http.StatusOK:
		return out, fmt.Errorf("documents: rendering a document: %d", status)
	}
	return out, nil
}
