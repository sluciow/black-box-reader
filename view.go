package main

import (
	"fmt"
	"image"
	"strings"

	"github.com/sluciow/black-box-reader/ui"
	"golang.org/x/image/draw"
)

// state is what the window shows. The part that reads the screen fills it in.
type state struct {
	found   bool
	name    string // the box that's open, or empty
	unsure  bool   // the last look wasn't clear
	guess   string // what it looked most like, then
	score   float64
	second  string
	other   float64
	strip   *image.RGBA // what it last looked at
	look    float64     // how long that took, in milliseconds
	fps     float64     // iRacing's own count, or 0
	problem string      // why it can't read right now
	note    string      // what the last button did
	changes int
	testing string // how the frame rate test is going, or empty

	keys    bool // the Keys page is open
	binds   binds
	setting string // the box that's waiting for a key, or empty
}

const (
	viewW, viewH = 440, 484
	btnFind      = iota
	btnTest
	btnSave
	btnDeck
	btnKeys
	btnDone
	btnUsual
	btnKey  = 100 // and the box's number
	btnRole = 200
)

type button struct {
	id         int
	x, y, w, h float64
	label      string
}

func buttons(s state) []button {
	if s.keys {
		out := []button{{btnUsual, 16, 440, 250, 32, "Use iRacing's usual keys"}, {btnDone, 276, 440, 148, 32, "Done"}}
		for i, t := range titles {
			label, y := s.binds.of(t.name), 62+float64(i)*30
			if s.setting == t.name {
				label = "Press a key…"
			}
			out = append(out, button{btnKey + i, 178, y, 164, 26, label}, button{btnRole + i, 350, y, 74, 26, "SimHub"})
		}
		return out
	}
	test := "Test frame rate"
	if s.testing != "" {
		test = "Stop the test"
	}
	return []button{
		{btnFind, 16, 372, 116, 34, "Find it again"},
		{btnTest, 142, 372, 134, 34, test},
		{btnSave, 286, 372, 138, 34, "Save log to send"},
		{btnKeys, 16, 414, 116, 34, "Keys"},
		{btnDeck, 142, 414, 282, 34, "Make Stream Deck buttons"},
	}
}

func view(c *ui.Canvas, s state) {
	th := ui.Dark
	c.Clear(th.Paper)
	defer func() {
		for _, b := range buttons(s) {
			col, ink := th.Sel, th.Ink
			if s.keys && b.id >= btnKey && b.id < btnRole && titles[b.id-btnKey].name == s.setting {
				col, ink = th.Orange, th.OnOrange
			}
			label := c.Fit(ui.Strong, 13, b.w-12, b.label)
			c.Box(b.x, b.y, b.w, b.h, 8, col)
			c.Write(ui.Strong, 13, ink, b.x+(b.w-c.Width(ui.Strong, 13, label))/2, b.y, b.h, label)
		}
	}()
	if s.keys {
		viewKeys(c, s)
		return
	}
	big, col := "None", th.Ink2
	switch {
	case s.problem != "":
		big = "Not reading"
	case !s.found:
		big = "Looking…"
	case s.name != "":
		big, col = s.name, th.Mustard
	}
	c.Write(ui.Text, 14, th.Ink2, 16, 12, 20, "Black box open now")
	px := 52.0
	for px > 20 && c.Width(ui.Title, px, big) > viewW-32 {
		px -= 2
	}
	c.Write(ui.Title, px, col, 16, 34, 70, big)

	y := 108.0
	about := ""
	switch {
	case s.problem != "":
		about = s.problem
	case !s.found:
		about = "Open any black box in iRacing and keep this window off it. The title is found by itself."
	case s.unsure:
		about = fmt.Sprintf("Not sure. Best guess: %s at %.0f%%, then %s at %.0f%%.", s.guess, s.score*100, s.second, s.other*100)
	case s.name != "":
		about = fmt.Sprintf("%.0f%% match. Next closest: %s at %.0f%%.", s.score*100, orNone(s.second), s.other*100)
	default:
		about = "No black box title there."
	}
	for i, l := range c.Wrap(ui.Text, 14, viewW-32, about) {
		c.Write(ui.Text, 14, th.Ink, 16, y+float64(i)*20, 20, l)
	}

	c.Write(ui.Strong, 13, th.Ink2, 16, 172, 18, "What it's looking at")
	c.Box(16, 194, viewW-32, 56, 6, th.Rail)
	if s.strip != nil && s.found && s.problem == "" {
		w, h := float64(s.strip.Rect.Dx()), float64(s.strip.Rect.Dy())
		by := min((viewW-48)/w, 44/h)
		p := func(v float64) int { return int(v * c.Scale) }
		draw.BiLinear.Scale(c.Img, image.Rect(p(24), p(222-h*by/2), p(24+w*by), p(222+h*by/2)), s.strip, s.strip.Rect, draw.Src, nil)
	}

	facts := []string{fmt.Sprintf("Looks 10 times a second. Each look takes %.1f ms.", s.look)}
	if s.fps > 0 {
		facts = append(facts, fmt.Sprintf("iRacing: %.0f frames a second.", s.fps))
	}
	facts = append(facts, fmt.Sprintf("Changes logged: %d.", s.changes))
	c.Write(ui.Text, 13, th.Ink2, 16, 260, 18, strings.Join(facts[:1], " "))
	c.Write(ui.Text, 13, th.Ink2, 16, 280, 18, strings.Join(facts[1:], " "))
	note := s.note
	if s.testing != "" {
		note = s.testing
	}
	for i, l := range c.Wrap(ui.Text, 13, viewW-32, note) {
		if i < 3 {
			c.Write(ui.Text, 13, th.Link, 16, 306+float64(i)*18, 18, l)
		}
	}
}

func viewKeys(c *ui.Canvas, s state) {
	th := ui.Dark
	c.Write(ui.Title, 22, th.Ink, 16, 6, 30, "Keys")
	c.Write(ui.Text, 13, th.Ink2, 16, 36, 20, "Click a key to change it, or SimHub to pick a Control Mapper role.")
	for i, t := range titles {
		c.Write(ui.Text, 14, th.Ink, 16, 62+float64(i)*30, 26, t.name)
	}
	for i, l := range c.Wrap(ui.Text, 13, viewW-32, s.note) {
		if i < 2 {
			c.Write(ui.Text, 13, th.Link, 16, 396+float64(i)*18, 18, l)
		}
	}
}

func orNone(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}
