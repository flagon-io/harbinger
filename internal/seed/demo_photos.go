package seed

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"time"

	"github.com/flagon-io/harbinger/internal/typeid"
)

// The demo's photos: what its technicians photographed on the last working day's visits (DemoPhotos, Files'), kept
// with the jobs they were taken on. Each is drawn here, a made-up picture of the work, never one taken of anything
// real, so nothing about it needs a license or a person's consent. Every ID is fixed: the files
// 019b0000-5eed-7000-804a-N and their one version each -804b-N.

// PhotoType is the media type every demo photo is in.
const PhotoType = "image/jpeg"

// Photo is one of the demo's photos: taken by a job's technician during its visit, and attached to the job.
type Photo struct {
	ID      typeid.FileID
	Version typeid.FileVersionID
	Name    string
	// Object is the key of the object its record is of (JobObject), and Record the record's ID, a TypeID.
	Object, Record string
	// TakenBy is the technician who took it, and TakenAt when, during the visit.
	TakenBy Account
	TakenAt time.Time
	// Bytes are the photo, a JPEG drawn by its scene: the same bytes every time.
	Bytes []byte
}

// shots are the demo's photos, each on the first done job of a kind: a name and the scene it shows.
var shots = []struct {
	job, name string
	scene     func(*canvas)
	// after is how far into the visit it was taken.
	after time.Duration
}{
	{"Seasonal maintenance", "Outdoor unit, before cleaning.jpg", func(c *canvas) { outdoorUnit(c, unitDirty) },
		5 * time.Minute},
	{"Seasonal maintenance", "Outdoor unit, after cleaning.jpg", func(c *canvas) { outdoorUnit(c, unitClean) },
		70 * time.Minute},
	{"Seasonal maintenance and filter", "Old filter.jpg", func(c *canvas) { filter(c, true) }, 10 * time.Minute},
	{"Seasonal maintenance and filter", "New filter fitted.jpg", func(c *canvas) { filter(c, false) },
		25 * time.Minute},
	{"No heat: diagnose and repair", "Burners lit after the repair.jpg", burners, 50 * time.Minute},
	{"Thermostat upgrade", "New thermostat on the wall.jpg", thermostat, 50 * time.Minute},
	{"Replace the old unit", "Old unit, before removal.jpg", func(c *canvas) { outdoorUnit(c, unitOld) },
		5 * time.Minute},
	{"Replace the old unit", "New unit installed.jpg", func(c *canvas) { outdoorUnit(c, unitNew) },
		100 * time.Minute},
}

// DemoPhotos are the demo's photos, on jobs (as DemoJobs makes them): each on the first done job of its kind, the
// last working day's, so always the same job whatever day it's seeded, taken during its visit.
func DemoPhotos(jobs []Job) []Photo {
	loc, err := time.LoadLocation(DemoZone)
	if err != nil {
		panic(err) // the binary carries the zone database (time/tzdata)
	}
	out := make([]Photo, 0, len(shots))
	for i, s := range shots {
		var j *Job
		for k := range jobs {
			if jobs[k].Summary == s.job && jobs[k].Status == "done" && jobs[k].Technician >= 0 {
				j = &jobs[k]
				break
			}
		}
		if j == nil {
			continue // no such job done: nothing to have photographed
		}
		start, err := time.ParseInLocation("2006-01-02T15:04:05", j.Start, loc)
		if err != nil {
			continue
		}
		out = append(out, Photo{ID: typeid.FileID(fixed(0x4a, i+1)), Version: typeid.FileVersionID(fixed(0x4b, i+1)),
			Name: s.name, Object: JobObject, Record: j.ID.String(), TakenBy: DemoTechnicians[j.Technician],
			TakenAt: start.Add(s.after).UTC(), Bytes: draw(int64(i+1), s.scene)})
	}
	return out
}

// The photos' size: a phone's 4:3, small enough to keep the demo light.
const photoWidth, photoHeight = 640, 480

// canvas is a photo being drawn, with its own generator for grain and dirt, seeded so it draws the same every time.
type canvas struct {
	img *image.RGBA
	rnd *rand.Rand
}

func draw(n int64, scene func(*canvas)) []byte {
	c := &canvas{img: image.NewRGBA(image.Rect(0, 0, photoWidth, photoHeight)),
		rnd: rand.New(rand.NewPCG(uint64(n), 0x5eed))} //nolint:gosec // a picture's grain, not a secret
	scene(c)
	c.finish()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, c.img, &jpeg.Options{Quality: 80}); err != nil {
		panic(err) // encoding into memory doesn't fail
	}
	return b.Bytes()
}

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }

// mix is a and b, t of the way from a to b.
func mix(a, b color.RGBA, t float64) color.RGBA {
	t = max(0, min(1, t))
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return rgb(f(a.R, b.R), f(a.G, b.G), f(a.B, b.B))
}

// blend lays col over what's at x, y, by alpha.
func (c *canvas) blend(x, y int, col color.RGBA, alpha float64) {
	if !(image.Point{X: x, Y: y}).In(c.img.Rect) {
		return
	}
	c.img.SetRGBA(x, y, mix(c.img.RGBAAt(x, y), col, alpha))
}

// fill paints r with col.
func (c *canvas) fill(r image.Rectangle, col color.RGBA) {
	r = r.Intersect(c.img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.img.SetRGBA(x, y, col)
		}
	}
}

// gradient paints r from top to bottom, from a to b.
func (c *canvas) gradient(r image.Rectangle, a, b color.RGBA) {
	r = r.Intersect(c.img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		col := mix(a, b, float64(y-r.Min.Y)/float64(max(1, r.Dy()-1)))
		for x := r.Min.X; x < r.Max.X; x++ {
			c.img.SetRGBA(x, y, col)
		}
	}
}

// disc paints a circle, its edge softened.
func (c *canvas) disc(cx, cy, radius float64, col color.RGBA) {
	for y := int(cy - radius - 1); y <= int(cy+radius+1); y++ {
		for x := int(cx - radius - 1); x <= int(cx+radius+1); x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			c.blend(x, y, col, radius-d+0.5)
		}
	}
}

// ring paints a circle's outline, width wide.
func (c *canvas) ring(cx, cy, radius, width float64, col color.RGBA) {
	for y := int(cy - radius - width); y <= int(cy+radius+width); y++ {
		for x := int(cx - radius - width); x <= int(cx+radius+width); x++ {
			d := math.Abs(math.Hypot(float64(x)-cx, float64(y)-cy) - radius)
			c.blend(x, y, col, width/2-d+0.5)
		}
	}
}

// specks scatters n blotches of col over r, up to size across.
func (c *canvas) specks(r image.Rectangle, n int, size float64, col color.RGBA) {
	for range n {
		x := float64(r.Min.X) + c.rnd.Float64()*float64(r.Dx())
		y := float64(r.Min.Y) + c.rnd.Float64()*float64(r.Dy())
		c.disc(x, y, 0.5+c.rnd.Float64()*size/2, col)
	}
}

// finish makes it look taken rather than drawn: a little grain, and the corners darker, as a phone's lens leaves them.
func (c *canvas) finish() {
	b := c.img.Rect
	cx, cy := float64(b.Dx())/2, float64(b.Dy())/2
	far := math.Hypot(cx, cy)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := c.img.RGBAAt(x, y)
			shade := 1 - 0.28*math.Pow(math.Hypot(float64(x)-cx, float64(y)-cy)/far, 2)
			grain := (c.rnd.Float64() - 0.5) * 10
			f := func(v uint8) uint8 { return uint8(max(0, min(255, float64(v)*shade+grain))) }
			c.img.SetRGBA(x, y, rgb(f(p.R), f(p.G), f(p.B)))
		}
	}
}

// The outdoor units a photo shows.
type unitLook int

const (
	unitDirty unitLook = iota // before its seasonal cleaning: leaves and dust in its fins
	unitClean                 // the same unit, cleaned
	unitOld                   // worn out, faded and rusting, waiting to be replaced
	unitNew                   // its replacement, new
)

// outdoorUnit is an outdoor unit on its pad beside a house's siding, as a technician photographs one.
func outdoorUnit(c *canvas, look unitLook) {
	w, h := photoWidth, photoHeight
	// The house's siding, its boards' shadows, and the ground in front.
	siding := rgb(214, 208, 192)
	c.fill(image.Rect(0, 0, w, 300), siding)
	for y := 0; y < 300; y += 22 {
		c.gradient(image.Rect(0, y, w, y+5), mix(siding, rgb(0, 0, 0), 0.25), siding)
	}
	c.gradient(image.Rect(0, 300, w, h), rgb(96, 74, 52), rgb(70, 52, 36))
	c.specks(image.Rect(0, 300, w, h), 900, 3, rgb(52, 38, 26))
	c.specks(image.Rect(0, 300, w, h), 300, 3, rgb(120, 96, 70))
	// The concrete pad.
	c.fill(image.Rect(120, 380, 520, 420), rgb(170, 168, 162))
	c.fill(image.Rect(120, 412, 520, 420), rgb(140, 138, 132))
	body, fins, top := rgb(196, 194, 186), rgb(110, 112, 110), rgb(150, 150, 146)
	switch look {
	case unitOld:
		body, fins, top = rgb(176, 166, 140), rgb(104, 92, 76), rgb(140, 128, 104)
	case unitNew:
		body, fins, top = rgb(234, 234, 230), rgb(96, 100, 104), rgb(70, 74, 78)
	case unitDirty, unitClean: // the same unit, its colors as they are
	}
	// The cabinet, its fins across the front, and the top with the fan's guard.
	c.fill(image.Rect(160, 150, 480, 385), body)
	c.fill(image.Rect(175, 185, 465, 370), fins)
	for x := 175; x < 465; x += 4 {
		c.fill(image.Rect(x, 185, x+1, 370), mix(fins, rgb(0, 0, 0), 0.35))
	}
	c.fill(image.Rect(150, 135, 490, 160), top)
	c.fill(image.Rect(150, 156, 490, 160), mix(top, rgb(0, 0, 0), 0.3))
	c.disc(320, 147, 70, mix(top, rgb(0, 0, 0), 0.4))
	for r := 15.0; r < 70; r += 9 {
		c.ring(320, 147, r, 1.5, mix(top, rgb(255, 255, 255), 0.2))
	}
	// The service panel and its label.
	c.fill(image.Rect(410, 190, 460, 300), mix(body, rgb(0, 0, 0), 0.08))
	c.fill(image.Rect(418, 200, 452, 222), rgb(238, 238, 232))
	// The refrigerant lines into the wall.
	c.fill(image.Rect(482, 200, 492, 300), rgb(40, 40, 40))
	c.fill(image.Rect(496, 205, 502, 300), rgb(176, 110, 70))
	c.fill(image.Rect(482, 196, 560, 206), rgb(40, 40, 40))
	switch look {
	case unitDirty:
		c.specks(image.Rect(175, 185, 465, 370), 160, 7, rgb(120, 92, 44))
		c.specks(image.Rect(175, 300, 465, 370), 110, 10, rgb(92, 100, 52))
		c.specks(image.Rect(120, 370, 520, 420), 120, 10, rgb(128, 90, 46))
	case unitOld:
		c.specks(image.Rect(160, 150, 480, 385), 220, 7, rgb(140, 84, 46))
		c.specks(image.Rect(175, 330, 465, 370), 120, 10, rgb(120, 70, 40))
		c.fill(image.Rect(250, 240, 300, 252), mix(fins, rgb(0, 0, 0), 0.5)) // a dent in its fins
	case unitClean, unitNew: // nothing on it
	}
}

// filter is an air filter laid on the floor, its pleats grey with dust when it's the old one.
func filter(c *canvas, dirty bool) {
	w, h := photoWidth, photoHeight
	// The floor's boards.
	for x, i := 0, 0; x < w; x, i = x+80, i+1 {
		col := rgb(168, 128, 88)
		if i%2 == 1 {
			col = rgb(156, 118, 80)
		}
		c.gradient(image.Rect(x, 0, x+80, h), col, mix(col, rgb(0, 0, 0), 0.15))
		c.fill(image.Rect(x, 0, x+2, h), rgb(110, 80, 52))
	}
	// The frame, and the pleats in it.
	c.fill(image.Rect(110, 70, 530, 410), rgb(196, 170, 120))
	pleat, shade := rgb(244, 244, 240), rgb(212, 214, 212)
	if dirty {
		pleat, shade = rgb(150, 142, 128), rgb(118, 110, 98)
	}
	for x := 130; x < 510; x += 16 {
		c.gradient(image.Rect(x, 90, x+8, 390), pleat, mix(pleat, shade, 0.6))
		c.gradient(image.Rect(x+8, 90, x+16, 390), shade, mix(shade, pleat, 0.3))
	}
	// The wire mesh over the pleats.
	for y := 90; y < 390; y += 36 {
		c.fill(image.Rect(130, y, 510, y+2), rgb(120, 120, 118))
	}
	if dirty {
		c.specks(image.Rect(130, 90, 510, 390), 320, 6, rgb(90, 84, 74))
		c.specks(image.Rect(130, 90, 510, 390), 60, 10, rgb(70, 64, 56))
	}
}

// burners is a furnace's burners lit behind its open panel, after a repair.
func burners(c *canvas) {
	w, h := photoWidth, photoHeight
	c.gradient(image.Rect(0, 0, w, h), rgb(70, 72, 76), rgb(40, 42, 46))
	// The opening, dark inside.
	c.fill(image.Rect(80, 120, 560, 380), rgb(22, 22, 26))
	c.fill(image.Rect(80, 340, 560, 380), rgb(90, 92, 96))
	// Each burner's tube and its flame: blue, as a good flame is.
	for i := range 5 {
		cx := 130 + float64(i)*95
		c.fill(image.Rect(int(cx)-22, 300, int(cx)+22, 340), rgb(120, 112, 100))
		for y := 180; y < 300; y++ {
			t := float64(300-y) / 120
			half := 22 * (1 - t) * (0.7 + 0.3*math.Sin(t*math.Pi))
			for x := int(cx - half); x <= int(cx+half); x++ {
				core := 1 - math.Abs(float64(x)-cx)/max(1, half)
				c.blend(x, y, mix(rgb(40, 90, 230), rgb(150, 200, 255), core*(1-t)), 0.85*(1-t*0.7))
			}
		}
	}
	// The gas valve and its pipe.
	c.fill(image.Rect(0, 400, w, 416), rgb(60, 60, 60))
	c.fill(image.Rect(260, 390, 340, 450), rgb(150, 30, 30))
}

// thermostat is a new thermostat on a living room's wall, warming the house to its set point.
func thermostat(c *canvas) {
	w, h := photoWidth, photoHeight
	c.gradient(image.Rect(0, 0, w, h), rgb(222, 214, 196), rgb(196, 186, 166))
	// The trim plate, the device's body and its round display, its ring orange as it heats.
	c.fill(image.Rect(225, 105, 415, 375), rgb(236, 234, 228))
	c.disc(320, 240, 92, rgb(196, 198, 200))
	c.disc(320, 240, 84, rgb(28, 30, 34))
	c.ring(320, 240, 64, 6, rgb(60, 62, 66))
	for a := 0.75 * math.Pi; a < 1.95*math.Pi; a += 0.01 {
		c.disc(320+64*math.Cos(a), 240+64*math.Sin(a), 3, rgb(240, 140, 40))
	}
	c.disc(320, 240, 20, rgb(240, 140, 40))
	// The light switch beside it.
	c.fill(image.Rect(470, 200, 530, 300), rgb(240, 238, 232))
	c.fill(image.Rect(492, 228, 508, 272), rgb(220, 218, 212))
}
