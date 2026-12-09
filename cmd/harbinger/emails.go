package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/service"
)

// The email gallery's files, from the docs site's root (web/docs): its data, every file of which is generated, and its
// pages, a folder each service under the hand-written emails/ section (index.mdx and meta.json stay).
const (
	galleryData  = "generated/emails"
	galleryPages = "content/docs/design-system/emails"
)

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
// the design system's pages at /design-system/emails. It reads no environment and connects to nothing.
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
// email's text and HTML as sent, and a page for each email in its service's folder.
func galleryFiles(emails []galleryEmail) map[string][]byte {
	files := map[string][]byte{}
	if emails == nil {
		emails = []galleryEmail{}
	}
	files[path.Join(galleryData, "index.json")] = jsonFile(struct {
		Generated string         `json:"generated"`
		Emails    []galleryEmail `json:"emails"`
	}{generatedBy, emails})
	pages := map[string][]string{}
	var services []string
	for _, e := range emails {
		if pages[e.Service] == nil {
			services = append(services, e.Service)
		}
		pages[e.Service] = append(pages[e.Service], e.ID)
		files[path.Join(galleryData, e.Service, e.ID+".txt")] = []byte(e.Text)
		files[path.Join(galleryData, e.Service, e.ID+".html")] = []byte(e.HTML)
		files[path.Join(galleryPages, e.Service, e.ID+".mdx")] = []byte("---\n" +
			"title: " + quoted(e.Name) + "\n" +
			"description: " + quoted(e.Description) + "\n" +
			"kind: reference\n" +
			"owner: \"@syntaqx\"\n" +
			"---\n\n" +
			"{/* Generated " + generatedBy + ". */}\n\n" +
			"<EmailSummary service=" + quoted(e.Service) + " id=" + quoted(e.ID) + " />\n\n" +
			"## As it renders\n\n" +
			"<EmailFrame service=" + quoted(e.Service) + " id=" + quoted(e.ID) + " />\n\n" +
			"## Plain text\n\n" +
			"<EmailText service=" + quoted(e.Service) + " id=" + quoted(e.ID) + " />\n")
	}
	for _, svc := range services {
		files[path.Join(galleryPages, svc, "meta.json")] = jsonFile(struct {
			Title string   `json:"title"`
			Pages []string `json:"pages"`
		}{strings.ToUpper(svc[:1]) + svc[1:], pages[svc]})
	}
	return files
}

// quoted is s as a double-quoted string, which YAML and JSX read alike.
func quoted(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // a string always encodes
	}
	return string(b)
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

// galleryDirs is the gallery's folders under root, from root: its data folder, and each folder under its pages'.
// Every file in them is generated.
func galleryDirs(root string) ([]string, error) {
	var dirs []string
	if _, err := os.Stat(filepath.Join(root, galleryData)); err == nil {
		dirs = append(dirs, galleryData)
	}
	entries, err := os.ReadDir(filepath.Join(root, galleryPages))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, path.Join(galleryPages, e.Name()))
		}
	}
	return dirs, nil
}

// galleryOnDisk is the gallery's files as they are under root, by the same paths as galleryFiles'.
func galleryOnDisk(root string) (map[string][]byte, error) {
	dirs, err := galleryDirs(root)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(rel)] = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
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
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
