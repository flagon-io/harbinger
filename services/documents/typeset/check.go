package typeset

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/language"

	documentsclient "github.com/flagon-io/harbinger/services/documents/client"
)

// Check says whether d is a document the model holds, and if not, why (wrapping ErrInvalid): every field its kind
// uses, within the limits, and nothing a reader couldn't read (an image without its description, a title missing).
func Check(d documentsclient.Document) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
	}
	if err := text("the title", d.Title, 1, 500, false); err != nil {
		return bad("%s", err)
	}
	if tag, err := language.Parse(d.Language); err != nil || d.Language == "" {
		return bad("the language isn't a BCP 47 tag, such as en or en-US")
	} else if base, conf := tag.Base(); conf == language.No || base.String() == "und" {
		return bad("the language names no language")
	}
	if d.Date.IsZero() || d.Date.Year() < 1970 || d.Date.Year() > 9999 {
		return bad("the date isn't one: between 1970 and 9999")
	}
	if d.Paper != documentsclient.PaperA4 && d.Paper != documentsclient.PaperLetter {
		return bad("the paper is %s or %s", documentsclient.PaperA4, documentsclient.PaperLetter)
	}
	if err := text("the footer", d.Footer, 0, 500, false); err != nil {
		return bad("%s", err)
	}
	if len(d.Blocks) == 0 || len(d.Blocks) > documentsclient.MaxBlocks {
		return bad("a document has 1 to %d blocks", documentsclient.MaxBlocks)
	}
	images := 0
	for i, b := range d.Blocks {
		if err := checkBlock(b); err != nil {
			return bad("block %d: %s", i, err)
		}
		if b.Kind == documentsclient.KindImage {
			images++
		}
	}
	if images > documentsclient.MaxImages {
		return bad("a document has at most %d images", documentsclient.MaxImages)
	}
	return nil
}

// checkBlock checks one block: its kind's fields, and no other's.
func checkBlock(b documentsclient.Block) error {
	used := map[string]bool{"level": b.Level != 0, "text": b.Text != "", "style": b.Style != "",
		"facts": b.Facts != nil, "columns": b.Columns != nil, "rows": b.Rows != nil, "foot": b.Foot != nil,
		"image": b.Image != nil}
	var fields []string
	switch b.Kind {
	case documentsclient.KindHeading:
		fields = []string{"level", "text"}
		if b.Level < 1 || b.Level > 3 {
			return errors.New("a heading's level is 1 to 3")
		}
		if err := text("a heading", b.Text, 1, 500, false); err != nil {
			return err
		}
	case documentsclient.KindParagraph:
		fields = []string{"text", "style"}
		if !slices.Contains([]string{documentsclient.StyleNormal, documentsclient.StyleStrong,
			documentsclient.StyleSmall}, b.Style) {
			return fmt.Errorf("a paragraph's style is %q, %q or none", documentsclient.StyleStrong,
				documentsclient.StyleSmall)
		}
		if err := text("a paragraph", b.Text, 1, documentsclient.MaxText, true); err != nil {
			return err
		}
	case documentsclient.KindFacts:
		fields = []string{"facts"}
		if len(b.Facts) == 0 || len(b.Facts) > 100 {
			return errors.New("facts are 1 to 100")
		}
		for _, f := range b.Facts {
			if err := text("a fact's label", f.Label, 1, 200, false); err != nil {
				return err
			}
			if err := text("a fact's value", f.Value, 0, documentsclient.MaxText, true); err != nil {
				return err
			}
		}
	case documentsclient.KindTable:
		fields = []string{"columns", "rows", "foot"}
		if err := checkTable(b); err != nil {
			return err
		}
	case documentsclient.KindImage:
		fields = []string{"image"}
		if err := checkImage(b.Image); err != nil {
			return err
		}
	case documentsclient.KindPageBreak:
	default:
		return fmt.Errorf("%q isn't a kind of block", b.Kind)
	}
	for name, set := range used {
		if set && !slices.Contains(fields, name) {
			return fmt.Errorf("a %s has no %s", b.Kind, name)
		}
	}
	return nil
}

func checkTable(b documentsclient.Block) error {
	if len(b.Columns) == 0 || len(b.Columns) > documentsclient.MaxColumns {
		return fmt.Errorf("a table has 1 to %d columns", documentsclient.MaxColumns)
	}
	for _, c := range b.Columns {
		if err := text("a column's label", c.Label, 1, 200, false); err != nil {
			return err
		}
	}
	if len(b.Rows) > documentsclient.MaxRows || len(b.Foot) > 20 {
		return fmt.Errorf("a table has at most %d rows, and 20 in its foot", documentsclient.MaxRows)
	}
	for _, rows := range [][][]string{b.Rows, b.Foot} {
		for _, row := range rows {
			if len(row) != len(b.Columns) {
				return fmt.Errorf("each of a table's rows has a cell for each of its %d columns", len(b.Columns))
			}
			for _, cell := range row {
				if err := text("a cell", cell, 0, documentsclient.MaxText, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkImage(img *documentsclient.Image) error {
	if img == nil {
		return errors.New("an image block has an image")
	}
	if len(img.PNG) == 0 || len(img.PNG) > documentsclient.MaxImage {
		return fmt.Errorf("an image is a PNG of at most %d bytes", documentsclient.MaxImage)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(img.PNG))
	if err != nil {
		return errors.New("an image is a PNG")
	}
	if cfg.Width > 4000 || cfg.Height > 4000 {
		return errors.New("an image is at most 4000 pixels a side")
	}
	if _, err := png.Decode(bytes.NewReader(img.PNG)); err != nil {
		return errors.New("an image is a PNG")
	}
	if err := text("an image's description", img.Alt, 1, 500, false); err != nil {
		return err
	}
	if img.Width < 10 || img.Width > 170 {
		return errors.New("an image is 10 to 170 millimetres wide")
	}
	return nil
}

// text checks s is between least and most characters of valid UTF-8, with no control characters but, where lines
// are allowed, line breaks and tabs.
func text(what, s string, least, most int, lines bool) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%s isn't valid UTF-8", what)
	}
	if n := utf8.RuneCountInString(s); n < least || n > most {
		if least > 0 {
			return fmt.Errorf("%s is %d to %d characters", what, least, most)
		}
		return fmt.Errorf("%s is at most %d characters", what, most)
	}
	if strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && (!lines || (r != '\n' && r != '\t'))
	}) {
		return fmt.Errorf("%s has a control character", what)
	}
	return nil
}
