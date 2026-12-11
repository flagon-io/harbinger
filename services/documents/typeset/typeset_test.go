package typeset_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
	"github.com/flagon-io/harbinger/services/documents/typeset"
	"github.com/flagon-io/harbinger/services/documents/typeset/typesettest"
)

// pixel is a 1x1 PNG.
var pixel, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

// sample is a document using every kind of block, in several scripts, with text that would be markup if anything
// read it as such.
func sample() documentsclient.Document {
	return documentsclient.Document{Title: `Quote Q-0001 #panic("title")`, Language: "en-US",
		Date: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), Paper: documentsclient.PaperLetter,
		Footer: "Quote Q-0001, revision 1",
		Blocks: []documentsclient.Block{
			documentsclient.Heading(1, `Quarterly maintenance plan ] [ #panic("heading")`),
			documentsclient.Paragraph(documentsclient.StyleNormal,
				"For Zoë 王小明, محمد, שלום, Привет, नमस्ते, สวัสดี, 한국어\nsecond line $x$ <label> @ref // not a comment"),
			{Kind: documentsclient.KindFacts, Facts: []documentsclient.Fact{{Label: "Quote", Value: "Q-0001"},
				{Label: "Expires", Value: `31 January 2027 #panic("fact")`}}},
			documentsclient.Heading(2, "What it offers"),
			{Kind: documentsclient.KindTable, Columns: []documentsclient.Column{{Label: "Item"},
				{Label: "Quantity", End: true}, {Label: "Amount", End: true}},
				Rows: [][]string{{"Seasonal maintenance visit", "1 visit", "129.00 USD"},
					{`#panic("cell")`, "", "0.00 USD"}},
				Foot: [][]string{{"Once", "", "129.00 USD"}}},
			documentsclient.Paragraph(documentsclient.StyleSmall, "Totals are before tax."),
			{Kind: documentsclient.KindPageBreak},
			documentsclient.Heading(2, "Accepted and signed"),
			documentsclient.Paragraph(documentsclient.StyleStrong, "By Avery Example"),
			{Kind: documentsclient.KindImage, Image: &documentsclient.Image{PNG: pixel,
				Alt: "The signature Avery Example drew", Width: 60}},
		}}
}

func TestRendersArchivalAccessiblePDFsTheSameEachTime(t *testing.T) {
	t.Parallel()
	ts := typesettest.Open(t)
	ctx := context.Background()
	first, err := ts.Render(ctx, sample())
	if err != nil {
		t.Fatal(err)
	}
	// Nothing in the document was read as markup: each #panic above would have stopped it.
	if !bytes.HasPrefix(first, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", first[:min(len(first), 16)])
	}
	// PDF/A-2a and PDF/UA-1, declared in its metadata, and tagged.
	for _, want := range []string{"<pdfaid:part>2</pdfaid:part>", "<pdfaid:conformance>A</pdfaid:conformance>",
		"<pdfuaid:part>1</pdfuaid:part>", "/StructTreeRoot", "/MarkInfo", "/Lang(en-US)"} {
		if !bytes.Contains(first, []byte(want)) {
			t.Errorf("the PDF doesn't have %s", want)
		}
	}
	// Deterministic: set again, in another directory, the same bytes; dated otherwise, other bytes.
	again, err := ts.Render(ctx, sample())
	if err != nil || !bytes.Equal(first, again) {
		t.Errorf("set twice, other bytes: %v", err)
	}
	later := sample()
	later.Date = later.Date.Add(time.Hour)
	if other, err := ts.Render(ctx, later); err != nil || bytes.Equal(first, other) {
		t.Errorf("dated otherwise, the same bytes: %v", err)
	}
}

func TestTextTheFontsCantSetIsRefused(t *testing.T) {
	t.Parallel()
	ts := typesettest.Open(t)
	d := sample()
	// Linear B, a script no one writes today, isn't in the fonts: PDF/A won't draw what it can't show.
	d.Blocks = append(d.Blocks, documentsclient.Paragraph("", "𐀀𐀁𐀂"))
	if _, err := ts.Render(context.Background(), d); !errors.Is(err, typeset.ErrUnsettable) {
		t.Errorf("unsettable text: %v", err)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	if err := typeset.Check(sample()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*documentsclient.Document){
		"no title":          func(d *documentsclient.Document) { d.Title = "" },
		"no language":       func(d *documentsclient.Document) { d.Language = "" },
		"a bad language":    func(d *documentsclient.Document) { d.Language = "not a tag" },
		"no date":           func(d *documentsclient.Document) { d.Date = time.Time{} },
		"another paper":     func(d *documentsclient.Document) { d.Paper = "a5" },
		"no blocks":         func(d *documentsclient.Document) { d.Blocks = nil },
		"an unknown kind":   func(d *documentsclient.Document) { d.Blocks[0].Kind = "script" },
		"a deep heading":    func(d *documentsclient.Document) { d.Blocks[0].Level = 4 },
		"a heading's style": func(d *documentsclient.Document) { d.Blocks[0].Style = documentsclient.StyleStrong },
		"a control char":    func(d *documentsclient.Document) { d.Blocks[1].Text = "a\x00b" },
		"a short row": func(d *documentsclient.Document) {
			d.Blocks[4].Rows = append(d.Blocks[4].Rows, []string{"one"})
		},
		"an image unsaid":  func(d *documentsclient.Document) { d.Blocks[9].Image.Alt = "" },
		"not a PNG":        func(d *documentsclient.Document) { d.Blocks[9].Image.PNG = []byte("GIF89a") },
		"an image too big": func(d *documentsclient.Document) { d.Blocks[9].Image.Width = 400 },
		"a title's lines":  func(d *documentsclient.Document) { d.Title = "a\nb" },
		"too long":         func(d *documentsclient.Document) { d.Blocks[1].Text = strings.Repeat("a", documentsclient.MaxText+1) },
	} {
		d := sample()
		img := *d.Blocks[9].Image
		d.Blocks[9].Image = &img
		change(&d)
		if err := typeset.Check(d); !errors.Is(err, typeset.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadConfigFailsClosed(t *testing.T) {
	t.Parallel()
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if _, err := typeset.LoadConfig(env(nil), config.EnvProduction); err == nil {
		t.Error("production without the setting started")
	}
	if c, err := typeset.LoadConfig(env(map[string]string{typeset.Setting: "none"}), config.EnvStaging); err != nil ||
		c.On() {
		t.Errorf("none: %+v %v", c, err)
	}
	// Locally, unset is bin/typesetter where it's been filled, and none here, where it hasn't.
	if c, err := typeset.LoadConfig(env(nil), config.EnvLocal); err != nil || c.On() {
		t.Errorf("local, with none filled: %+v %v", c, err)
	}
	if c, err := typeset.LoadConfig(env(map[string]string{typeset.Setting: "/opt/typesetter"}),
		config.EnvLocal); err != nil || c.Dir != "/opt/typesetter" {
		t.Errorf("local, set: %+v %v", c, err)
	}
	if _, err := (typeset.Config{Dir: t.TempDir()}).Open(1); err == nil ||
		!strings.Contains(err.Error(), typeset.Setting) {
		t.Errorf("an empty directory: %v", err)
	}
}
