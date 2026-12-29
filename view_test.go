package main

import (
	"archive/zip"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"math/rand"

	"github.com/sluciow/black-box-reader/ui"
)

// BLACKBOX_VIEW is a folder to save pictures of the window in.
func TestView(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	p := place{20, 20, 1}
	strip := crop(paint(300, 60, 20, 20, 6, 1, 0, .2, scenes["track"], r), p.strip())
	fuel := crop(paint(300, 60, 20, 20, 3, 1, 0, .2, scenes["track"], r), p.strip())
	for name, s := range map[string]state{
		"looking": {},
		"readme":  {found: true, name: "Fuel", score: .99, second: "Tires", other: .53, strip: fuel, look: .6, fps: 144, changes: 12},
		"open":    {found: true, name: titles[6].name, score: .98, second: "In-Car Adjustments", other: .8, strip: strip, look: .6, fps: 144, changes: 12, note: "With reading: 143.8 frames a second. Without: 144.1. If iRacing's frame rate is capped, both show the cap, so uncap it for a fair test."},
		"unsure":  {found: true, name: "Fuel", unsure: true, guess: "Fuel", score: .7, second: "Tires", other: .68, strip: strip, testing: "Testing the frame rate: 25 seconds left. Reading is on."},
		"keys":    {keys: true, binds: binds{"Tires": "SimHub: Tires", "Weather": "Ctrl+Shift+NumMinus"}, setting: "Fuel", note: "Press the key for Fuel, with Ctrl, Shift or Alt if you like. Esc leaves it as it was."},
		"covered": {found: true, problem: "Something is covering the black box, or iRacing is minimized."},
	} {
		c := ui.Canvas{Scale: 2}
		c.Resize(viewW*2, viewH*2)
		view(&c, s)
		if dir := os.Getenv("BLACKBOX_VIEW"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, c.Img)
			f.Close()
		}
	}
	page := buttons(state{keys: true})
	for i, b := range page {
		if b.x < 0 || b.x+b.w > viewW || b.y+b.h > viewH {
			t.Errorf("%+v is off the window", b)
		}
		for _, o := range page[:i] {
			if b.x < o.x+o.w && o.x < b.x+b.w && b.y < o.y+o.h && o.y < b.y+b.h {
				t.Errorf("%q and %q overlap", b.label, o.label)
			}
		}
	}
	for _, b := range buttons(state{}) {
		if b.id != btnFind && b.id != btnTest && b.id != btnSave && b.id != btnDeck && b.id != btnKeys || b.x+b.w > viewW || b.y+b.h > viewH {
			t.Errorf("%+v", b)
		}
	}
}

func TestDiary(t *testing.T) {
	d := diary{dir: filepath.Join(t.TempDir(), "log")}
	strip := crop(paint(60, 30, 5, 5, 3, 1, 0, .2, scenes["track"], rand.New(rand.NewSource(1))), place{5, 5, 1}.strip())
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	if err := d.add(now, "change", reading{name: "Fuel", score: .99}, .5, strip); err != nil {
		t.Fatal(err)
	}
	if err := d.add(now.Add(time.Second), "change", reading{}, .5, nil); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "send.zip")
	if err := d.pack(to); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(to)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 {
		t.Errorf("%d files in the zip", len(z.File))
	}
}
