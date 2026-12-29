package main

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"time"
)

const maxPictures = 3000 // about 15 MB

// diary keeps what was read, with a small picture of the title each time, so a wrong answer can be looked into. The
// pictures only ever show the title's own strip of the screen.
type diary struct {
	dir      string
	pictures int
	last     time.Time // of the last picture
}

// add writes one line. With a picture it can be checked later.
func (d *diary) add(now time.Time, what string, r reading, look float64, strip *image.RGBA) error {
	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		return err
	}
	pic := ""
	if strip != nil && d.pictures < maxPictures {
		pic = now.Format("0102-150405.000") + ".png"
		f, err := os.Create(filepath.Join(d.dir, pic))
		if err != nil {
			return err
		}
		err = png.Encode(f, strip)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
		d.pictures++
		d.last = now
	}
	file := filepath.Join(d.dir, "log.csv")
	_, gone := os.Stat(file)
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if gone != nil {
		w.Write([]string{"time", "what", "read", "match", "second", "second match", "look ms", "picture"})
	}
	name := r.name
	if name == "" {
		name = "None"
	}
	w.Write([]string{now.Format("2006-01-02 15:04:05.000"), what, name, fmt.Sprintf("%.3f", r.score), r.second, fmt.Sprintf("%.3f", r.secondScore), fmt.Sprintf("%.2f", look), pic})
	w.Flush()
	return w.Error()
}

// pack puts the log and its pictures in one file to send.
func (d *diary) pack(to string) (err error) {
	files, err := os.ReadDir(d.dir)
	if err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
	}()
	z := zip.NewWriter(out)
	for _, f := range files {
		in, err := os.Open(filepath.Join(d.dir, f.Name()))
		if err != nil {
			return err
		}
		w, err := z.Create(f.Name())
		if err == nil {
			_, err = io.Copy(w, in)
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return z.Close()
}
