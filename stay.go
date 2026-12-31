package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"
)

// watcher is what it takes to answer another program. The tests have a made-up one.
type watcher interface {
	once() (string, error)
	near() (name string, known bool) // a quick look at the box's usual place alone, if that's known
	rest(time.Duration)
}

const (
	between = 15 * time.Millisecond // between two looks for a box that's opening
	enough  = time.Second           // by then it isn't going to show
)

// stay answers another program for as long as that one runs, so it doesn't have to start this one for every look. Each
// line it gets is one question, with one line back. It looks at the screen only for a question.
//
//	read        which box is open
//	until Fuel  the same, but as soon as it's Fuel, or after a second
//
// An answer that starts with "! " is why it can't tell. gone is called as soon as the other program is.
func stay(in io.Reader, out io.Writer, w watcher, gone func()) {
	asked := make(chan string)
	go func() {
		defer close(asked)
		lines := bufio.NewScanner(in)
		for lines.Scan() {
			asked <- strings.TrimSpace(lines.Text())
		}
		gone()
	}()
	for q := range asked {
		say, err := answer(q, w)
		if err != nil {
			say = "! " + strings.ReplaceAll(err.Error(), "\n", " ")
		}
		fmt.Fprintln(out, say)
	}
}

func answer(q string, w watcher) (string, error) {
	if q == "read" {
		return w.once()
	}
	box, ok := strings.CutPrefix(q, "until ")
	if !ok {
		return "", fmt.Errorf("%q isn't something it knows", q)
	}
	want, err := boxNamed(box)
	if err != nil {
		return "", err
	}
	return until(w, want)
}

// until looks at the box's usual place until want shows there. Only if it never does, it looks everywhere.
func until(w watcher, want string) (string, error) {
	for start := time.Now(); time.Since(start) < enough; {
		w.rest(between)
		name, known := w.near()
		if !known {
			break
		}
		if name == want {
			return want, nil
		}
	}
	return w.once()
}
