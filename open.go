package main

import (
	"errors"
	"fmt"
	"strings"
)

// iRacing's usual key for each box. -key is for anyone who has changed theirs.
var usualKeys = map[string]string{
	"Lap Timing": "F1", "Standings": "F2", "Relative": "F3", "Fuel": "F4", "Tires": "F5", "Tire Info": "F6",
	"Pit-Stop Adjustments": "F7", "In-Car Adjustments": "F8", "Quick Settings": "F9", "Radio": "F10", "Weather": "F11",
}

type order struct {
	read bool   // only say which box is open
	open string // the box to open
	key  chord
}

// chord is a key with whatever is held down with it, as Windows numbers them.
type chord struct {
	hold []int
	key  int
}

const usage = `Run it with nothing to open its window, or with:
  -read              say which black box is open
  -open Fuel         press Fuel's key, unless Fuel is already open
  -open Fuel -key F4 the same, if you've changed the key in iRacing`

// fromName is what a copy of the program called "Open Fuel.exe" does, so a Stream Deck button only has to open a file.
// "Open Fuel with Ctrl+F4.exe" uses another key.
func fromName(file string) []string {
	if i := strings.LastIndexAny(file, `/\`); i >= 0 {
		file = file[i+1:]
	}
	if n := len(file) - len(".exe"); n > 0 && strings.EqualFold(file[n:], ".exe") {
		file = file[:n]
	}
	if len(file) < 5 || !strings.EqualFold(file[:5], "open ") {
		return nil
	}
	if box, key, ok := strings.Cut(file[5:], " with "); ok {
		return []string{"-open", box, "-key", key}
	}
	return []string{"-open", file[5:]}
}

func parse(args []string) (o order, err error) {
	key := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-read":
			o.read = true
		case "-open", "-key":
			if i+1 == len(args) {
				return o, errors.New(args[i] + " needs something after it.\n" + usage)
			}
			if args[i] == "-key" {
				key = args[i+1]
			} else if o.open, err = boxNamed(args[i+1]); err != nil {
				return o, err
			}
			i++
		default:
			return o, fmt.Errorf("%q isn't something it knows. If a box's name has a space, put it in quotes.\n%s", args[i], usage)
		}
	}
	if o.read == (o.open != "") {
		return o, errors.New(usage)
	}
	if o.open != "" {
		if key == "" {
			key = usualKeys[o.open]
		}
		o.key, err = parseKey(key)
	}
	return o, err
}

// boxNamed is forgiving about capitals, spaces and dashes.
func boxNamed(s string) (string, error) {
	plain := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
	}
	var all []string
	for _, t := range titles {
		if plain(t.name) == plain(s) {
			return t.name, nil
		}
		all = append(all, t.name)
	}
	return "", fmt.Errorf("%q isn't a black box. They are %s.", s, strings.Join(all, ", "))
}

func parseKey(s string) (c chord, err error) {
	parts := strings.Split(strings.ToUpper(strings.ReplaceAll(s, " ", "")), "+")
	for _, p := range parts[:len(parts)-1] {
		vk := map[string]int{"SHIFT": 0x10, "CTRL": 0x11, "ALT": 0x12}[p]
		if vk == 0 {
			return c, fmt.Errorf("%q can't be held with a key. Use Ctrl, Shift or Alt.", p)
		}
		c.hold = append(c.hold, vk)
	}
	last := parts[len(parts)-1]
	var n int
	switch {
	case len(last) == 1 && (last[0] >= 'A' && last[0] <= 'Z' || last[0] >= '0' && last[0] <= '9'):
		c.key = int(last[0])
	case strings.HasPrefix(last, "F"):
		if _, e := fmt.Sscanf(last[1:]+" ", "%d ", &n); e == nil && n >= 1 && n <= 24 && fmt.Sprint("F", n) == last {
			c.key = 0x6F + n
		}
	}
	if c.key == 0 {
		return c, fmt.Errorf("%q isn't a key it can press. Use F1 to F24, a letter or a number.", s)
	}
	return c, nil
}

// opener is what it takes to open a box: looking, and pressing its key. The tests have a made-up one.
type opener interface {
	once() (string, error)
	press(chord) error
	rest() // a moment between looks
}

// openBox presses the box's key only when it's certain that the box isn't open, because the same key closes it. When it
// can't tell, it presses nothing.
func openBox(o opener, want string, key chord) (string, error) {
	now, err := o.once()
	if err != nil {
		return "", fmt.Errorf("Pressed nothing: %w", err)
	}
	if now == want {
		return want + " is already open.", nil
	}
	if err := o.press(key); err != nil {
		return "", fmt.Errorf("Pressed nothing: %w", err)
	}
	// Waiting for it to show also keeps a quick second push of the button from closing it again.
	for range 8 {
		o.rest()
		if after, err := o.once(); err == nil && after == want {
			return "Opened " + want + ".", nil
		}
	}
	return "", fmt.Errorf("Pressed the key, but %s didn't open. Is it on another key in iRacing?", want)
}
