// Black box reader says which of iRacing's black boxes is open, by looking at the box's yellow title on the screen.
package main

import (
	"bytes"
	"embed"
	"image"
	"image/png"
	"math"
	"slices"
	"sync"

	"golang.org/x/image/draw"
)

// How yellow each point of a title is, cut from pictures of the real boxes. Only the letters are kept.
//
//go:embed titles/*.png
var titleFiles embed.FS

type title struct {
	name string
	mask *plane
}

var titles = []title{
	{"Lap Timing", loadTitle("lap-timing")},
	{"Standings", loadTitle("standings")},
	{"Relative", loadTitle("relative")},
	{"Fuel", loadTitle("fuel")},
	{"Tires", loadTitle("tires")},
	{"Tire Info", loadTitle("tire-info")},
	{"Pit-Stop Adjustments", loadTitle("pit-stop-adjustments")},
	{"In-Car Adjustments", loadTitle("in-car-adjustments")},
	{"Quick Settings", loadTitle("quick-settings")},
	{"Radio", loadTitle("radio")},
	{"Weather", loadTitle("weather")},
}

func loadTitle(file string) *plane {
	b, err := titleFiles.ReadFile("titles/" + file + ".png")
	if err != nil {
		panic(err) // it's part of the program, and the tests load it
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	p := newPlane(img.Bounds().Dx(), img.Bounds().Dy())
	for i := range p.v {
		r, _, _, _ := img.At(i%p.w, i/p.w).RGBA()
		p.v[i] = float32(r) / 0xFFFF
	}
	return p
}

// plane is how title-yellow each point of a picture is, from 0 to 1.
type plane struct {
	w, h int
	v    []float32
}

func newPlane(w, h int) *plane { return &plane{w, h, make([]float32, w*h)} }

// yellow leaves out white, gray, blue and most of the scenery, so what shows through the box hardly matters.
func yellow(img *image.RGBA) *plane {
	p := newPlane(img.Rect.Dx(), img.Rect.Dy())
	for y := range p.h {
		row := img.Pix[y*img.Stride:]
		for x := range p.w {
			r, g, b := int(row[x*4]), int(row[x*4+1]), int(row[x*4+2])
			if d := min(r, g) - b - 40; d > 0 {
				p.v[y*p.w+x] = min(1, float32(d)/134)
			}
		}
	}
	return p
}

type sized struct {
	t     int
	scale int // thousandths
}

var (
	resizing sync.Mutex
	resized  = map[sized]*plane{}
)

// at is a title's letters at another size.
func at(t int, scale float64) *plane {
	m := titles[t].mask
	if scale == 1 {
		return m
	}
	k := sized{t, int(math.Round(scale * 1000))}
	resizing.Lock()
	defer resizing.Unlock()
	if p := resized[k]; p != nil {
		return p
	}
	src := image.NewGray(image.Rect(0, 0, m.w+2, m.h+2)) // with an edge around it, so the letters' edges stay soft
	for i, v := range m.v {
		src.Pix[(i/m.w+1)*src.Stride+i%m.w+1] = uint8(v*255 + .5)
	}
	w, h := int(math.Round(float64(m.w)*scale)), int(math.Round(float64(m.h)*scale))
	pad := int(math.Ceil(scale))
	dst := image.NewGray(image.Rect(0, 0, w+2*pad, h+2*pad))
	draw.BiLinear.Transform(dst, [6]float64{scale, 0, float64(pad) - scale, 0, scale, float64(pad) - scale}, src, src.Rect, draw.Src, nil)
	p := newPlane(max(w, 1), max(h, 1))
	for i := range p.v {
		p.v[i] = float32(dst.GrayAt(i%p.w+pad, i/p.w+pad).Y) / 255
	}
	if len(resized) > 2000 {
		clear(resized)
	}
	resized[k] = p
	return p
}

// Where a title starts on the screen, and its size next to the pictures the letters came from. Every box's title starts
// in the same place.
type place struct {
	X, Y  int
	Scale float64
}

const slack = 4 // how far off, in the pictures' own points, a title may be from its place

// strip is the part of the screen that holds the longest title.
func (p place) strip() image.Rectangle {
	w, h := 0, 0
	for _, t := range titles {
		w, h = max(w, t.mask.w), max(h, t.mask.h)
	}
	px := func(n int) int { return int(math.Ceil(float64(n) * p.Scale)) }
	return image.Rect(p.X-px(slack), p.Y-px(slack), p.X+px(w+2*slack), p.Y+px(h+slack))
}

const (
	sure   = 0.80 // a match this good is a title
	unsure = 0.55 // and one this good might be
	lead   = 0.05 // how far ahead of the next best one it has to be
)

type reading struct {
	name        string // empty when no box is open
	score       float64
	second      string
	secondScore float64
	unsure      bool
	at          image.Point // where the title starts in the strip
	scale       float64
}

// match slides a title over the picture. It's 1 for a perfect match, and yellow anywhere else in the title's rows counts
// against it, which is what tells "TIRES" from "TIRE INFO". The title has to start inside within.
func match(s, t *plane, within image.Rectangle) (best float64, where image.Point) {
	var tt float64
	for _, v := range t.v {
		tt += float64(v * v)
	}
	rows := make([]float64, s.h+1)
	for y := range s.h {
		rows[y+1] = rows[y]
		for _, v := range s.v[y*s.w : (y+1)*s.w] {
			rows[y+1] += float64(v * v)
		}
	}
	within = within.Intersect(image.Rect(0, 0, s.w-t.w+1, s.h-t.h+1))
	for y := within.Min.Y; y < within.Max.Y; y++ {
		ss := rows[y+t.h] - rows[y]
		if ss < tt*.1 { // hardly any yellow: too little to be this title
			continue
		}
		for x := within.Min.X; x < within.Max.X; x++ {
			var st float32
			for ty := range t.h {
				a, b := t.v[ty*t.w:(ty+1)*t.w], s.v[(y+ty)*s.w+x:]
				b = b[:len(a)]
				for i, v := range a {
					st += v * b[i]
				}
			}
			if c := float64(st) / math.Sqrt(ss*tt); c > best {
				best, where = c, image.Pt(x, y)
			}
		}
	}
	return
}

// read says which title is in the strip.
func read(s *plane, scale float64) reading {
	// Nearly always the title is right where the last one was, and looking only there is much less work.
	c := int(math.Ceil(slack * scale))
	if r := readAt(s, scale, image.Rect(c-1, c-1, c+2, c+2)); r.score >= .9 && !r.unsure {
		return r
	}
	r := readAt(s, scale, anywhere)
	if r.score >= .9 || r.score < unsure {
		return r
	}
	// A size worked out from a short title can be slightly off for a long one.
	for _, by := range []float64{.96, .975, .985, 1.015, 1.025, 1.04} {
		if q := readAt(s, scale*by, anywhere); q.score > r.score {
			r = q
		}
	}
	return r
}

var anywhere = image.Rect(0, 0, 1<<20, 1<<20)

func readAt(s *plane, scale float64, within image.Rectangle) reading {
	r := reading{scale: scale}
	for i, t := range titles {
		c, where := match(s, at(i, scale), within)
		if c > r.score {
			r.second, r.secondScore = r.name, r.score
			r.name, r.score, r.at = t.name, c, where
		} else if c > r.secondScore {
			r.second, r.secondScore = t.name, c
		}
	}
	if r.score < sure || r.score-r.secondScore < lead {
		r.unsure = r.score >= unsure
		if !r.unsure {
			r.name = ""
		}
	}
	return r
}

// find looks over a whole screen for any of the titles, at any size from about half to four times the pictures'.
func find(img *image.RGBA) (place, reading, bool) {
	p := yellow(img)
	var best reading
	var where place
	for _, box := range clumps(p) {
		w, h := float64(box.Dx()), float64(box.Dy())
		for i, t := range titles {
			tw, th := float64(t.mask.w), float64(t.mask.h)
			scale := w / tw
			if scale < .5 || scale > 4 || h/th < scale*.8-.1 || h/th > scale*1.2+.1 {
				continue
			}
			s := newPlane(box.Dx()+8, box.Dy()+8)
			for y := range s.h {
				for x := range s.w {
					if sx, sy := box.Min.X+x-4, box.Min.Y+y-4; sx >= 0 && sy >= 0 && sx < p.w && sy < p.h {
						s.v[y*s.w+x] = p.v[sy*p.w+sx]
					}
				}
			}
			for _, by := range []float64{1, .97, 1.03} {
				try := scale * by
				if math.Abs(try-1) < .03 {
					try = 1
				}
				c, pt := match(s, at(i, try), anywhere)
				if c > best.score {
					best = reading{name: t.name, score: c, scale: try}
					where = place{box.Min.X - 4 + pt.X, box.Min.Y - 4 + pt.Y, try}
				}
			}
		}
	}
	return where, best, best.score >= sure
}

// clumps finds pieces of yellow that are close enough together, side by side, to be one line of lettering.
func clumps(p *plane) []image.Rectangle {
	type run struct{ x0, x1, y, group int }
	var runs []run
	var parent []int
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	const gap = 14
	var above []run
	for y := range p.h {
		var here []run
		for x, v := range p.v[y*p.w : (y+1)*p.w] {
			if v < .35 {
				continue
			}
			if n := len(here); n > 0 && x-here[n-1].x1 <= gap {
				here[n-1].x1 = x
			} else {
				here = append(here, run{x, x, y, 0})
			}
		}
		i := 0
		for k := range here {
			here[k].group = len(parent)
			parent = append(parent, len(parent))
			for i < len(above) && above[i].x1 < here[k].x0 {
				i++
			}
			for j := i; j < len(above) && above[j].x0 <= here[k].x1; j++ {
				parent[root(here[k].group)] = root(above[j].group)
			}
		}
		runs, above = append(runs, here...), here
	}
	boxes := map[int]image.Rectangle{}
	for _, r := range runs {
		g := root(r.group)
		boxes[g] = boxes[g].Union(image.Rect(r.x0, r.y, r.x1+1, r.y+1))
	}
	var out []image.Rectangle
	for _, b := range boxes {
		if b.Dx() >= 15 && b.Dy() >= 5 && b.Dy() <= 60 && b.Dx() <= 900 && b.Dx() > 2*b.Dy() {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b image.Rectangle) int {
		if a.Min.Y != b.Min.Y {
			return a.Min.Y - b.Min.Y
		}
		return a.Min.X - b.Min.X
	})
	return out
}

// settle waits for the same answer twice in a row, so one odd picture doesn't show.
type settle struct{ now, next string }

func (s *settle) see(name string) (changed bool) {
	changed = name == s.next && name != s.now
	if s.next = name; changed {
		s.now = name
	}
	return
}
