package main

import (
	"bytes"
	"slices"
	"testing"
)

const docsRoot = "../../web/docs"

// The committed gallery is what make generate writes now: no email missing, changed or left over.
func TestEmailGalleryIsCurrent(t *testing.T) {
	t.Parallel()
	emails, err := gallery(hosted())
	if err != nil {
		t.Fatal(err)
	}
	want := galleryFiles(emails)
	got, err := galleryOnDisk(docsRoot)
	if err != nil {
		t.Fatal(err)
	}
	for p, b := range want {
		if g, ok := got[p]; !ok {
			t.Errorf("web/docs/%s is missing: run make generate", p)
		} else if !bytes.Equal(g, b) {
			t.Errorf("web/docs/%s is out of date: run make generate", p)
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("web/docs/%s is no longer generated: run make generate", p)
		}
	}
}

// Writing the gallery twice gives the same files, and removes an email's files once it's gone.
func TestWriteGallery(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	emails, err := gallery(hosted())
	if err != nil {
		t.Fatal(err)
	}
	if len(emails) == 0 {
		t.Fatal("no emails: identity sends some")
	}
	if err := writeGallery(root, galleryFiles(emails)); err != nil {
		t.Fatal(err)
	}
	if err := writeGallery(root, galleryFiles(emails[:1])); err != nil {
		t.Fatal(err)
	}
	got, err := galleryOnDisk(root)
	if err != nil {
		t.Fatal(err)
	}
	want := galleryFiles(emails[:1])
	if len(got) != len(want) {
		var paths []string
		for p := range got {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		t.Errorf("after removing emails, %d files, want %d: %v", len(got), len(want), paths)
	}
}
