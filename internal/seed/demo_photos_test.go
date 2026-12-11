package seed_test

import (
	"bytes"
	"image/jpeg"
	"net/http"
	"testing"
	"time"

	"github.com/flagon-io/harbinger/internal/seed"
	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's photos are the same whatever day it's seeded: the same IDs, on the same done jobs, by their technicians,
// during their visits, with the same bytes, each a small JPEG.
func TestDemoPhotos(t *testing.T) {
	t.Parallel()
	monday := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	friday := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	jobs := seed.DemoJobs(monday)
	a, b := seed.DemoPhotos(jobs), seed.DemoPhotos(seed.DemoJobs(friday))
	if len(a) != 8 || len(b) != len(a) {
		t.Fatalf("%d and %d photos, want 8 each", len(a), len(b))
	}
	ids := map[typeid.FileID]bool{}
	for i, p := range a {
		q := b[i]
		if p.ID != q.ID || p.Version != q.Version || p.Record != q.Record || p.Name != q.Name ||
			p.TakenBy.ID != q.TakenBy.ID || !bytes.Equal(p.Bytes, q.Bytes) {
			t.Errorf("%s: not the same on another day", p.Name)
		}
		if ids[p.ID] {
			t.Errorf("%s: its ID %s is another's", p.Name, p.ID)
		}
		ids[p.ID] = true
		var job *seed.Job
		for k := range jobs {
			if jobs[k].ID.String() == p.Record {
				job = &jobs[k]
			}
		}
		if p.Object != seed.JobObject || job == nil || job.Status != "done" ||
			seed.DemoTechnicians[job.Technician].ID != p.TakenBy.ID {
			t.Errorf("%s: on %s %s, by %s: want a done job, by its technician", p.Name, p.Object, p.Record,
				p.TakenBy.Name)
			continue
		}
		start, _ := time.ParseInLocation("2006-01-02T15:04:05", job.Start, mustZone(t))
		if p.TakenAt.Before(start) || p.TakenAt.After(start.Add(time.Duration(job.Duration)*time.Second)) {
			t.Errorf("%s: taken at %s, outside its visit from %s", p.Name, p.TakenAt, start)
		}
		if http.DetectContentType(p.Bytes) != seed.PhotoType || len(p.Bytes) > 96<<10 {
			t.Errorf("%s: %s, %d bytes", p.Name, http.DetectContentType(p.Bytes), len(p.Bytes))
		}
		if _, err := jpeg.Decode(bytes.NewReader(p.Bytes)); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}

func mustZone(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(seed.DemoZone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
