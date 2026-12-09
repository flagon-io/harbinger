package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/service"
)

// The email gallery's files, from the docs site's root (web/docs): every file in it is generated. The gallery's one
// page (content/docs/design-system/emails) is hand-written, and lists whatever the index holds, so a new email needs
// no page of its own.
const galleryData = "generated/emails"

// galleryEmail is one email as the gallery's index lists it: a hosted service's preview, rendered as sent.
type galleryEmail struct {
	Service     string `json:"service"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	To          string `json:"to"`
	Subject     string `json:"subject"`
	Text        string `json:"text"`
	HTML        string `json:"html"`
}

// runEmails writes the email gallery (make generate): every hosted service's previews (mail.Previewer), rendered for
// the design system's page at /design-system/emails. It reads no environment and connects to nothing.
func runEmails(args []string) error {
	flags := flag.NewFlagSet("emails", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	out := flags.String("out", filepath.Join("web", "docs"), "the docs site's root")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return errors.New("usage: harbinger emails [--out web/docs]")
	}
	emails, err := gallery(hosted())
	if err != nil {
		return err
	}
	return writeGallery(*out, galleryFiles(emails))
}

// gallery is every email services send, a service's in its own order, the services by name.
func gallery(services []service.Service) ([]galleryEmail, error) {
	services = slices.Clone(services)
	slices.SortFunc(services, func(a, b service.Service) int { return strings.Compare(a.Name(), b.Name()) })
	var emails []galleryEmail
	for _, svc := range services {
		p, ok := svc.(mail.Previewer)
		if !ok {
			continue
		}
		previews := p.EmailPreviews()
		if err := mail.Check(previews); err != nil {
			return nil, fmt.Errorf("%s's email previews: %w", svc.Name(), err)
		}
		for _, pv := range previews {
			emails = append(emails, galleryEmail{Service: svc.Name(), ID: pv.ID, Name: pv.Name,
				Description: pv.Description, To: pv.Message.To, Subject: pv.Message.Subject, Text: pv.Message.Text,
				HTML: pv.Message.HTML})
		}
	}
	return emails, nil
}

const generatedBy = "by make generate (harbinger emails), from each service's EmailPreviews: change them there, never here"

// galleryFiles is the gallery's files, by their slash-separated paths from the docs site's root: the index, each
// email's text and HTML as sent.
func galleryFiles(emails []galleryEmail) map[string][]byte {
	files := map[string][]byte{}
	if emails == nil {
		emails = []galleryEmail{}
	}
	files[path.Join(galleryData, "index.json")] = jsonFile(struct {
		Generated string         `json:"generated"`
		Emails    []galleryEmail `json:"emails"`
	}{generatedBy, emails})
	for _, e := range emails {
		files[path.Join(galleryData, e.Service, e.ID+".txt")] = []byte(e.Text)
		files[path.Join(galleryData, e.Service, e.ID+".html")] = []byte(e.HTML)
	}
	return files
}

func jsonFile(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err) // strings alone: they always encode
	}
	return buf.Bytes()
}

// galleryDirs is the gallery's folders under root, from root: its data folder, if it's there.
func galleryDirs(root string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(root, galleryData)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return []string{galleryData}, nil
}

// galleryOnDisk is the gallery's files as they are under root, by the same paths as galleryFiles'.
func galleryOnDisk(root string) (map[string][]byte, error) {
	dirs, err := galleryDirs(root)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	fsys := os.DirFS(root)
	for _, dir := range dirs {
		err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			files[p] = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// writeGallery replaces the gallery's folders under root with files: the old ones are removed first, so an email no
// longer sent leaves nothing behind.
func writeGallery(root string, files map[string][]byte) error {
	dirs, err := galleryDirs(root)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(dir))); err != nil {
			return err
		}
	}
	for p, b := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //nolint:gosec // checked in, so readable by all
			return err
		}
		if err := os.WriteFile(full, b, 0o644); err != nil { //nolint:gosec // checked in, so readable by all
			return err
		}
	}
	return nil
}
