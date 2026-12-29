package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/sluciow/black-box-reader/irsdk"
	"github.com/sluciow/black-box-reader/ui"
)

// It looks at the screen, the way a screenshot does, and at the frame rate iRacing shares. The only key it ever
// presses is a box's own. It sends nothing anywhere, except a role to SimHub on the same PC.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	registerClass   = user32.NewProc("RegisterClassExW")
	createWindow    = user32.NewProc("CreateWindowExW")
	defWindowProc   = user32.NewProc("DefWindowProcW")
	postQuit        = user32.NewProc("PostQuitMessage")
	getMessage      = user32.NewProc("GetMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	invalidate      = user32.NewProc("InvalidateRect")
	adjustRect      = user32.NewProc("AdjustWindowRectEx")
	loadCursor      = user32.NewProc("LoadCursorW")
	messageBox      = user32.NewProc("MessageBoxW")
	beginPaint      = user32.NewProc("BeginPaint")
	endPaint        = user32.NewProc("EndPaint")
	getDC           = user32.NewProc("GetDC")
	releaseDC       = user32.NewProc("ReleaseDC")
	clientRect      = user32.NewProc("GetClientRect")
	windowRect      = user32.NewProc("GetWindowRect")
	toScreen        = user32.NewProc("ClientToScreen")
	enumWindows     = user32.NewProc("EnumWindows")
	windowTitle     = user32.NewProc("GetWindowTextW")
	isVisible       = user32.NewProc("IsWindowVisible")
	isMinimized     = user32.NewProc("IsIconic")
	windowAt        = user32.NewProc("WindowFromPoint")
	inFront         = user32.NewProc("GetForegroundWindow")
	sendInput       = user32.NewProc("SendInput")
	keyMeans        = user32.NewProc("MapVirtualKeyW")
	keyState        = user32.NewProc("GetKeyState")
	createMenu      = user32.NewProc("CreatePopupMenu")
	appendMenu      = user32.NewProc("AppendMenuW")
	trackMenu       = user32.NewProc("TrackPopupMenu")
	destroyMenu     = user32.NewProc("DestroyMenu")
	createMutex     = kernel32.NewProc("CreateMutexW")
	ancestor        = user32.NewProc("GetAncestor")
	systemMetrics   = user32.NewProc("GetSystemMetrics")
	realPixels      = user32.NewProc("SetProcessDpiAwarenessContext")
	getDeviceCaps   = gdi32.NewProc("GetDeviceCaps")
	setPixels       = gdi32.NewProc("SetDIBitsToDevice")
	createDC        = gdi32.NewProc("CreateCompatibleDC")
	createBitmap    = gdi32.NewProc("CreateDIBSection")
	selectObject    = gdi32.NewProc("SelectObject")
	deleteObject    = gdi32.NewProc("DeleteObject")
	copyBits        = gdi32.NewProc("BitBlt")
	shellExecute    = shell32.NewProc("ShellExecuteW")
)

type rect struct{ l, t, r, b int32 }

func (r rect) image() image.Rectangle {
	return image.Rect(int(r.l), int(r.t), int(r.r), int(r.b))
}

type bitmapInfo struct {
	size          uint32
	w, h          int32
	planes, bits  uint16
	packed, bytes uint32
	x, y          int32
	used, needed  uint32
	_             [4]uint32
}

func utf(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("?")
	}
	return p
}

// camera copies parts of the screen.
type camera struct {
	tall       *camera // for the column, so the two sizes don't keep replacing each other
	dc, bitmap uintptr
	bits       unsafe.Pointer
	w, h       int
}

func (c *camera) wide(r image.Rectangle) *image.RGBA {
	if c.tall == nil {
		c.tall = &camera{}
	}
	return c.tall.take(r)
}

func (c *camera) take(r image.Rectangle) *image.RGBA {
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	if c.dc == 0 {
		c.dc, _, _ = createDC.Call(0)
	}
	if c.w != w || c.h != h {
		head := bitmapInfo{size: 40, w: int32(w), h: int32(-h), planes: 1, bits: 32}
		var bits unsafe.Pointer
		b, _, _ := createBitmap.Call(c.dc, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if b == 0 {
			return nil
		}
		selectObject.Call(c.dc, b)
		if c.bitmap != 0 {
			deleteObject.Call(c.bitmap)
		}
		c.bitmap, c.bits, c.w, c.h = b, bits, w, h
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return nil
	}
	ok, _, _ := copyBits.Call(c.dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.Min.X), uintptr(r.Min.Y), 0x00CC0020)
	releaseDC.Call(0, screen)
	if ok == 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	src := unsafe.Slice((*byte)(c.bits), w*h*4)
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img
}

var (
	simFound  uintptr
	enumerate = syscall.NewCallback(func(h, _ uintptr) uintptr {
		var b [64]uint16
		n, _, _ := windowTitle.Call(h, uintptr(unsafe.Pointer(&b)), uintptr(len(b)))
		if v, _, _ := isVisible.Call(h); v != 0 && strings.HasPrefix(syscall.UTF16ToString(b[:n]), "iRacing.com Simulator") {
			simFound = h
			return 0
		}
		return 1
	})
)

// simWindow is iRacing's own window, or 0. Only the reading goroutine calls it.
func simWindow() uintptr {
	simFound = 0
	enumWindows.Call(enumerate, 0)
	return simFound
}

func inside(h uintptr) image.Rectangle {
	var r rect
	var at [2]int32
	clientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	toScreen.Call(h, uintptr(unsafe.Pointer(&at)))
	return r.image().Add(image.Pt(int(at[0]), int(at[1])))
}

func wholeScreen() image.Rectangle {
	get := func(n uintptr) int { v, _, _ := systemMetrics.Call(n); return int(int32(v)) }
	x, y := get(76), get(77)
	return image.Rect(x, y, x+get(78), y+get(79))
}

// inTheWay says if some other window covers the title.
func inTheWay(sim uintptr, p image.Point) bool {
	if m, _, _ := isMinimized.Call(sim); m != 0 {
		return true
	}
	h, _, _ := windowAt.Call(uintptr(uint32(int32(p.X))) | uintptr(uint32(int32(p.Y)))<<32)
	root, _, _ := ancestor.Call(h, 2)
	return root != sim
}

// hidden is how much of iRacing's window is behind other windows, from 0 to 1. This program's own window doesn't count.
func (a *app) hidden(sim uintptr, area image.Rectangle) float64 {
	const across, down = 24, 12
	n := 0
	for y := range down {
		for x := range across {
			p := image.Pt(area.Min.X+(2*x+1)*area.Dx()/(2*across), area.Min.Y+(2*y+1)*area.Dy()/(2*down))
			if inTheWay(sim, p) && inTheWay(a.hwnd, p) {
				n++
			}
		}
	}
	return float64(n) / (across * down)
}

type spot struct {
	Place place
	W, H  int // iRacing's window when it was found
}

type app struct {
	hwnd   uintptr
	canvas ui.Canvas
	bgr    []byte
	log    diary
	home   string

	mu        sync.Mutex
	s         state
	lookFor   bool // "Find it again" was pressed
	startTest bool // "Test frame rate" was pressed
}

var me *app

func (a *app) set(f func(s *state)) {
	a.mu.Lock()
	f(&a.s)
	a.mu.Unlock()
	invalidate.Call(a.hwnd, 0, 0)
}

const (
	often     = 100 * time.Millisecond
	testPart  = 5 * time.Second
	testParts = 12
	settling  = 2 * time.Second // iRacing's frame rate is an average, so the start of each part still has the last one in it
)

// watch reads the screen until the program closes.
func (a *app) watch() {
	runtime.LockOSThread()
	var (
		cam                camera
		sim                uintptr
		area               image.Rectangle
		at                 spot
		found              bool // it has a place to look
		proven             bool // and has read a title there, so it isn't an old place that's no longer right
		lastTitle          time.Time
		nextSweep          time.Time
		sweep              int
		nextNote           time.Time
		problem            string // why the last search couldn't see the game
		steady             settle
		looks              int
		lookSum            float64
		nextSim, nextFind  time.Time
		lastUnsure         time.Time
		game               *irsdk.Map
		testFrom           time.Time
		sum                [2]float64
		count              [2]int
		file               = filepath.Join(a.home, "place.json")
		noteErr            = func(err error) { a.set(func(s *state) { s.note = "Couldn't write the log: " + err.Error() }) }
		lastTick, tickSeen = -1, time.Time{}
	)
	for now := range time.Tick(often) {
		a.mu.Lock()
		again, press := a.lookFor, a.startTest
		a.lookFor, a.startTest = false, false
		a.mu.Unlock()

		if now.After(nextSim) {
			nextSim = now.Add(time.Second)
			was, wasArea := sim, area
			if sim = simWindow(); sim != 0 {
				if m, _, _ := isMinimized.Call(sim); m == 0 {
					area = inside(sim)
				}
			} else {
				area = wholeScreen()
			}
			if sim != was || area.Size() != wasArea.Size() {
				found, proven, problem, nextFind = false, false, "", now
				if old, ok := remembered(file, area); ok && sim != 0 {
					at, found = old, true
				}
			}
			if game == nil {
				game, _ = irsdk.Open()
			}
		}
		if again {
			found, proven, nextFind = false, false, now
			a.set(func(s *state) { s.note = "Open any black box, and it'll be found." })
		}

		fps := 0.0
		if game != nil {
			if f, err := irsdk.Read(game.Mem); err == nil {
				if f.Tick != lastTick {
					lastTick, tickSeen = f.Tick, now
				}
				if n, ok := f.Num("FrameRate", 0); ok && now.Sub(tickSeen) < 3*time.Second {
					fps = n
				}
			}
			if now.Sub(tickSeen) > 5*time.Second && now.After(nextSim.Add(-often)) { // closed, or between sessions
				game.Close()
				game = nil
			}
		}

		// The frame rate test turns reading on and off, five seconds at a time.
		reading := true
		if press {
			switch {
			case !testFrom.IsZero():
				testFrom = time.Time{}
				a.set(func(s *state) { s.testing, s.note = "", "Test stopped." })
			case fps == 0 || !proven:
				a.set(func(s *state) {
					s.note = "To test the frame rate, be on track in iRacing with the black box found first."
				})
			default:
				testFrom, sum, count = now, [2]float64{}, [2]int{}
			}
		}
		if !testFrom.IsZero() {
			part := int(now.Sub(testFrom) / testPart)
			on := part % 2
			if part >= testParts || fps == 0 {
				testFrom = time.Time{}
				note := "The test stopped, because iRacing stopped sending its frame rate."
				if part >= testParts && count[0] > 0 && count[1] > 0 {
					off, with := sum[0]/float64(count[0]), sum[1]/float64(count[1])
					note = fmt.Sprintf("With reading: %.1f frames a second. Without: %.1f. If iRacing's frame rate is capped, both show the cap, so uncap it for a fair test.", with, off)
					if err := a.log.add(now, note, reading0, 0, nil); err != nil {
						noteErr(err)
					}
				}
				a.set(func(s *state) { s.testing, s.note = "", note })
			} else {
				reading = on == 1
				if now.Sub(testFrom)%testPart > settling {
					sum[on] += fps
					count[on]++
				}
				left := int((testParts*testPart - now.Sub(testFrom)).Seconds()) + 1
				a.set(func(s *state) {
					s.fps = fps
					s.testing = fmt.Sprintf("Testing the frame rate: %d seconds left. Reading is %s.", left, [2]string{"off", "on"}[on])
				})
			}
		}
		if !reading {
			continue
		}

		// An old place is only a hint, so until a title has been read there it keeps searching the whole window too.
		if !proven && !now.Before(nextFind) {
			nextFind = now.Add(2 * time.Second)
			from := time.Now()
			p, q, ok, wrong := a.look(&cam, area, sim, area)
			if problem = wrong; ok {
				at, found, proven, lastTitle = spot{p, area.Dx(), area.Dy()}, true, true, now
				a.keep(file, at, sim != 0)
				a.set(func(s *state) {
					s.note = fmt.Sprintf("Found the title of %s, at %d%% of the usual size.", q.name, int(p.Scale*100+.5))
				})
			}
			if sim != 0 && (ok || now.After(nextNote)) { // so the log shows what happened when it can't find the box
				nextNote = now.Add(10 * time.Second)
				what := fmt.Sprintf("searched %v, found %v at %d,%d size %.3f %s", area, ok, p.X, p.Y, p.Scale, wrong)
				if err := a.log.add(now, what, q, float64(time.Since(from).Microseconds())/1000, nil); err != nil {
					noteErr(err)
				}
			}
		}
		if !found {
			steady = settle{}
			a.set(func(s *state) {
				s.found, s.name, s.unsure, s.fps, s.problem, s.strip = false, "", false, fps, problem, nil
			})
			continue
		}

		strip := at.Place.strip().Add(area.Min)
		middle := image.Pt(strip.Min.X+strip.Dx()/2, strip.Min.Y+strip.Dy()/2)
		if sim != 0 && inTheWay(sim, middle) {
			steady = settle{}
			if !testFrom.IsZero() { // it isn't reading, so there'd be nothing to compare
				testFrom = time.Time{}
				a.set(func(s *state) { s.testing, s.note = "", "The test stopped, because the black box got covered." })
			}
			a.set(func(s *state) {
				s.found, s.fps, s.problem = true, fps, "Something is covering the black box, or iRacing is minimized."
			})
			continue
		}
		start := time.Now()
		img, r := a.glance(&cam, &at.Place, area)
		if img == nil {
			a.set(func(s *state) { s.problem = "Windows wouldn't give a picture of the screen." })
			continue
		}
		took := float64(time.Since(start).Microseconds()) / 1000
		looks++
		lookSum += took
		average := lookSum / float64(looks)
		if looks == 100 { // so it follows what it's like now
			looks, lookSum = 50, lookSum/2
		}
		if !r.unsure && r.name != "" && r.scale != at.Place.Scale {
			if r.score >= .9 {
				at.Place.Scale = r.scale // a long title gives the size more exactly
			}
		}
		if r.name != "" && !r.unsure {
			if lastTitle = now; !proven {
				proven = true
				a.keep(file, at, sim != 0)
			}
		} else if proven && now.Sub(lastTitle) > 3*time.Second && now.After(nextSweep) {
			// Most likely no box is open. It may also have been moved, so search the window a piece at a time, which is
			// too little work at once to notice.
			nextSweep = now.Add(500 * time.Millisecond)
			const wide, step = 900, 500
			x := area.Min.X + sweep*step
			if sweep++; x+wide >= area.Max.X {
				sweep = 0
			}
			if p, q, ok, _ := a.look(&cam, image.Rect(x, area.Min.Y, x+wide, area.Max.Y).Intersect(area), sim, area); ok {
				at, lastTitle, steady = spot{p, area.Dx(), area.Dy()}, now, settle{}
				a.keep(file, at, sim != 0)
				a.set(func(s *state) { s.note = "The black box moved. Found it again." })
				if sim != 0 {
					what := fmt.Sprintf("moved to %d,%d size %.3f", p.X, p.Y, p.Scale)
					if err := a.log.add(now, what, q, 0, nil); err != nil {
						noteErr(err)
					}
				}
				continue
			}
		}

		changed := false
		if !r.unsure {
			changed = steady.see(r.name)
		}
		// Pictures are only kept while iRacing itself is on the screen there.
		if sim != 0 {
			what := ""
			switch {
			case changed:
				what = "change"
			case r.unsure && now.Sub(lastUnsure) > 2*time.Second:
				what, lastUnsure = "not sure", now
			case now.Sub(a.log.last) > 30*time.Second:
				what = "check"
			}
			if what != "" {
				a.log.last = now
				if err := a.log.add(now, what, r, took, img); err != nil {
					noteErr(err)
				}
			}
		}
		a.set(func(s *state) {
			s.found, s.problem, s.name, s.unsure = proven, "", steady.now, r.unsure
			if !proven {
				s.problem = problem
			}
			s.guess, s.score, s.second, s.other, s.strip, s.look, s.fps = r.name, r.score, r.second, r.secondScore, img, average, fps
			if changed {
				s.changes++
			}
		})
	}
}

// glance reads the title at a place, or above or below it, and moves the place along if the title has moved.
func (a *app) glance(cam *camera, at *place, area image.Rectangle) (*image.RGBA, reading) {
	img := cam.take(at.strip().Add(area.Min))
	if img == nil {
		return nil, reading{}
	}
	r := read(yellow(img), at.Scale)
	if r.name != "" && !r.unsure && r.score >= .9 {
		return img, r
	}
	// Boxes aren't all the same height, so the title may have moved up or down.
	tall := at.column().Add(area.Min).Intersect(area)
	if tall.Empty() {
		return img, r
	}
	wide := cam.wide(tall)
	if wide == nil {
		return img, r
	}
	var own rect
	windowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&own)))
	blank(wide, own.image().Sub(tall.Min))
	if p, q, ok := follow(wide, at.Scale); ok && q.score > r.score {
		at.Y = p.Y + tall.Min.Y - area.Min.Y
		r = q
		if moved := cam.take(at.strip().Add(area.Min)); moved != nil {
			img = moved
		}
	}
	return img, r
}

// remembered is the place from last time, if iRacing's window is still the same size.
func remembered(file string, area image.Rectangle) (old spot, ok bool) {
	b, err := os.ReadFile(file)
	ok = err == nil && json.Unmarshal(b, &old) == nil && old.W == area.Dx() && old.H == area.Dy() && old.Place.Scale >= .6 && old.Place.Scale < 5
	return
}

// once reads the open box a single time, for a button or a script. It gives "None" when no box is open, and an error when
// it can't tell.
func (a *app) once() (string, error) {
	start := time.Now()
	sim := simWindow()
	if sim == 0 {
		return "", errors.New("iRacing isn't running")
	}
	if m, _, _ := isMinimized.Call(sim); m != 0 {
		return "", errors.New("iRacing is minimized")
	}
	var cam camera
	area, file := inside(sim), filepath.Join(a.home, "place.json")
	r, img := reading{}, (*image.RGBA)(nil)
	at, ok := remembered(file, area)
	seen := false // the box's usual place was in view, so an overlay elsewhere on the screen doesn't matter
	if ok {
		s := at.Place.strip().Add(area.Min)
		if ok = !inTheWay(sim, image.Pt(s.Min.X+s.Dx()/2, s.Min.Y+s.Dy()/2)); ok {
			img, r = a.glance(&cam, &at.Place, area)
			if seen = img != nil; r.unsure {
				a.log.add(time.Now(), "not sure", r, 0, img)
				return "", fmt.Errorf("it isn't sure what's open. The best guess is %s", r.name)
			}
			ok = seen && r.name != ""
		}
	}
	if !ok { // nothing there, so look everywhere before saying that no box is open
		p, q, found, problem := a.look(&cam, area, sim, area)
		if r = (reading{}); found {
			r, at = q, spot{p, area.Dx(), area.Dy()}
			a.keep(file, at, true)
			img = cam.take(p.strip().Add(area.Min))
		} else if problem != "" && !seen {
			return "", errors.New(problem)
		}
	}
	a.log.add(time.Now(), "once", r, float64(time.Since(start).Microseconds())/1000, img)
	if r.name == "" {
		return "None", nil
	}
	return r.name, nil
}

// obey does what a button or a script asked for.
func (a *app) obey(args []string) (string, error) {
	o, err := parse(args)
	if err != nil {
		return "", err
	}
	if o.read {
		return a.once()
	}
	// One at a time, so a quick second push can't press the key again before the box shows.
	const alreadyThere = 183
	if h, _, e := createMutex.Call(0, 0, uintptr(unsafe.Pointer(utf("BlackBoxReaderOpen")))); h == 0 || e == syscall.Errno(alreadyThere) {
		return "", errors.New("Pressed nothing: the last push is still being dealt with")
	}
	if o.key == "" {
		o.key = loadBinds(a.home).of(o.open)
	}
	say, err := openBox(a, o.open, o.key)
	if err == nil {
		a.log.add(time.Now(), say, reading0, 0, nil)
	}
	return say, err
}

func (a *app) rest() { time.Sleep(60 * time.Millisecond) }

// press presses a key in iRacing, the way a keyboard does. It won't if some other program would get it.
// A SimHub role goes to SimHub instead.
func (a *app) press(key string) error {
	if role, is := roleIn(key); is {
		return newSimHub().tap(role) // it only reaches the virtual controller, so it doesn't matter what's in front
	}
	c, err := parseKey(key)
	if err != nil {
		return err
	}
	front, _, _ := inFront.Call()
	if front == 0 || front != simWindow() {
		return errors.New("iRacing isn't the window you're in, so click it first")
	}
	type input struct {
		kind  uint32
		_     uint32
		vk    uint16
		scan  uint16
		flags uint32
		time  uint32
		_     uint32
		extra uintptr
		_     [8]byte
	}
	send := func(vk int, up bool) error {
		scan, _, _ := keyMeans.Call(uintptr(vk), 0)
		in := input{kind: 1, scan: uint16(scan), flags: 8} // by its place on the keyboard, which games look at
		if extended(vk) {
			in.flags |= 1
		}
		if up {
			in.flags |= 2
		}
		if n, _, err := sendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)); n != 1 {
			return fmt.Errorf("Windows wouldn't press the key: %w", err)
		}
		return nil
	}
	keys := append(append([]int(nil), c.hold...), c.key)
	var failed error
	down := 0
	for _, k := range keys {
		if failed = send(k, false); failed != nil {
			break
		}
		down++
	}
	time.Sleep(50 * time.Millisecond) // long enough for the game to notice
	for i := down - 1; i >= 0; i-- {
		if err := send(keys[i], true); failed == nil {
			failed = err
		}
	}
	return failed
}

// look searches part of iRacing's window for a title. The place it gives is counted from the window's corner.
func (a *app) look(cam *camera, part image.Rectangle, sim uintptr, area image.Rectangle) (p place, r reading, ok bool, problem string) {
	img := cam.wide(part)
	if img == nil {
		return p, r, false, "Windows wouldn't give a picture of the screen."
	}
	if sim != 0 && part == area && black(img) {
		return p, r, false, "iRacing's picture comes out black. Set it to run in a borderless window, not full screen."
	}
	var own rect // or it would find the title in its own picture
	windowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&own)))
	blank(img, own.image().Sub(part.Min))
	p, r, ok = find(img)
	p.X += part.Min.X - area.Min.X
	p.Y += part.Min.Y - area.Min.Y
	if sim == 0 {
		return p, r, ok, ""
	}
	if ok {
		s := p.strip().Add(area.Min)
		if !inTheWay(sim, image.Pt(s.Min.X+s.Dx()/2, s.Min.Y+s.Dy()/2)) {
			return p, r, true, ""
		}
		r = reading{} // it's in another window, such as a picture of a black box
	}
	if part == area && a.hidden(sim, area) > .04 {
		problem = "Another window is in front of iRacing. The black box can only be found where iRacing shows, so click iRacing first."
	}
	return p, r, false, problem
}

// keep remembers the place for next time.
func (a *app) keep(file string, at spot, game bool) {
	if !game {
		return
	}
	if b, err := json.Marshal(at); err == nil {
		os.MkdirAll(a.home, 0o755)
		os.WriteFile(file, b, 0o644)
	}
}

var reading0 reading // for a line in the log that isn't about a box

func black(img *image.RGBA) bool {
	for i := 0; i < len(img.Pix); i += 4 * 97 {
		if img.Pix[i] > 2 || img.Pix[i+1] > 2 || img.Pix[i+2] > 2 {
			return false
		}
	}
	return true
}

func blank(img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		clear(img.Pix[y*img.Stride+r.Min.X*4 : y*img.Stride+r.Max.X*4])
	}
}

func (a *app) click(id int) {
	if id >= btnRole {
		a.pickRole(titles[id-btnRole].name, 62+float64(id-btnRole)*30+26)
		return
	}
	if id >= btnKey {
		box := titles[id-btnKey].name
		a.set(func(s *state) {
			s.setting, s.note = box, "Press the key for "+box+", with Ctrl, Shift or Alt if you like. Esc leaves it as it was."
		})
		return
	}
	switch id {
	case btnKeys:
		b := loadBinds(a.home)
		a.set(func(s *state) { s.keys, s.binds, s.setting, s.note = true, b, "", "" })
	case btnDone:
		a.set(func(s *state) { s.keys, s.setting, s.note = false, "", "" })
	case btnUsual:
		a.bind("", "")
	case btnFind:
		a.mu.Lock()
		a.lookFor = true
		a.mu.Unlock()
	case btnTest:
		a.mu.Lock()
		a.startTest = true
		a.mu.Unlock()
	case btnDeck:
		dir, err := a.makeButtons()
		if err != nil {
			a.set(func(s *state) { s.note = "Couldn't make the buttons: " + err.Error() })
			return
		}
		a.set(func(s *state) {
			s.note = "Made one file for each black box. Their folder is open. On the Stream Deck, add an Open action and choose the file."
		})
		shellExecute.Call(a.hwnd, 0, uintptr(unsafe.Pointer(utf(dir))), 0, 0, 1)
	case btnSave:
		to := filepath.Join(a.home, "black-box-log.zip")
		if err := a.log.pack(to); err != nil {
			note := "Couldn't save the log: " + err.Error()
			if os.IsNotExist(err) {
				note = "Nothing is logged yet. It logs while iRacing is running."
			}
			a.set(func(s *state) { s.note = note })
			return
		}
		a.set(func(s *state) { s.note = "Saved black-box-log.zip. Its folder is open." })
		shellExecute.Call(a.hwnd, 0, uintptr(unsafe.Pointer(utf(a.home))), 0, 0, 1)
	}
}

// pickRole shows SimHub's roles in a menu under the box's button.
func (a *app) pickRole(box string, y float64) {
	a.set(func(s *state) { s.setting, s.note = "", "" })
	roles, err := newSimHub().roles()
	if err != nil {
		a.set(func(s *state) { s.note = err.Error() + "." })
		return
	}
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	for i, r := range roles {
		appendMenu.Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(utf(strings.ReplaceAll(r, "&", "&&")))))
	}
	at := [2]int32{int32(424 * a.canvas.Scale), int32(y * a.canvas.Scale)}
	toScreen.Call(a.hwnd, uintptr(unsafe.Pointer(&at)))
	const returnIt, rightEdge = 0x100, 0x8
	n, _, _ := trackMenu.Call(menu, returnIt|rightEdge, uintptr(at[0]), uintptr(at[1]), 0, a.hwnd, 0)
	if n > 0 && int(n) <= len(roles) {
		a.bind(box, rolePrefix+roles[n-1])
	}
}

// bind sets a box's key. With no box, they all go back to iRacing's usual keys.
func (a *app) bind(box, key string) {
	all := loadBinds(a.home)
	note := "They're all back to iRacing's usual keys."
	if box == "" {
		all = binds{}
	} else {
		all[box] = key
		note = "Saved. " + box + " is on " + key + ". Use the same key in iRacing."
		if role, is := roleIn(key); is {
			note = "Saved. " + box + " uses the role " + role + ". That role's button has to open " + box + " in iRacing."
		}
		if other := all.sharedWith(box); other != "" {
			note = "Saved, but " + other + " is on " + key + " too. Change one of them."
		}
	}
	if err := all.save(a.home); err != nil {
		note = "Couldn't save it: " + err.Error()
	}
	a.set(func(s *state) { s.binds, s.setting, s.note = all, "", note })
}

// typed takes a key for the box that's waiting for one, and says if it did.
func (a *app) typed(vk int) bool {
	a.mu.Lock()
	box := a.s.setting
	a.mu.Unlock()
	if box == "" {
		return false
	}
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C: // only held so far
		return true
	case 0x1B:
		a.set(func(s *state) { s.setting, s.note = "", "" })
		return true
	}
	name := keyName(vk, func(vk int) bool {
		n, _, _ := keyState.Call(uintptr(vk))
		return n&0x8000 != 0
	})
	if name == "" {
		a.set(func(s *state) { s.note = "It can't use that key. Press another, or Esc." })
		return true
	}
	a.bind(box, name)
	return true
}

// makeButtons copies the program once for each box. A copy opens the box it's named after.
func (a *app) makeButtons() (string, error) {
	me, err := os.Executable()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(me)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(a.home, "Stream Deck")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, t := range titles {
		if err := os.WriteFile(filepath.Join(dir, "Open "+t.name+".exe"), b, 0o755); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func (a *app) paint() {
	var ps [10]uint64 // a PAINTSTRUCT is 72 bytes
	dc, _, _ := beginPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	var r rect
	clientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	if dc == 0 || r.r <= 0 || r.b <= 0 {
		return
	}
	a.mu.Lock()
	s := a.s
	a.mu.Unlock()
	a.canvas.Resize(int(r.r), int(r.b))
	view(&a.canvas, s)
	pix := a.canvas.Img.Pix
	if len(a.bgr) != len(pix) {
		a.bgr = make([]byte, len(pix))
	}
	for i := 0; i+3 < len(pix); i += 4 {
		a.bgr[i], a.bgr[i+1], a.bgr[i+2] = pix[i+2], pix[i+1], pix[i]
	}
	head := bitmapInfo{size: 40, w: r.r, h: -r.b, planes: 1, bits: 32}
	setPixels.Call(dc, 0, 0, uintptr(r.r), uintptr(r.b), 0, 0, 0, uintptr(r.b), uintptr(unsafe.Pointer(&a.bgr[0])), uintptr(unsafe.Pointer(&head)), 0)
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0002: // closed
		postQuit.Call(0)
		return 0
	case 0x000F: // paint
		me.hwnd = hwnd
		me.paint()
		return 0
	case 0x0014: // the background, which paint covers
		return 1
	case 0x0100, 0x0104: // a key, and one with Alt or F10
		if me.typed(int(wp)) {
			return 0
		}
	case 0x0201: // a click
		x, y := float64(int16(lp))/me.canvas.Scale, float64(int16(lp>>16))/me.canvas.Scale
		me.mu.Lock()
		s := me.s
		me.mu.Unlock()
		for _, b := range buttons(s) {
			if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
				me.click(b.id)
			}
		}
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func main() {
	runtime.LockOSThread()
	if realPixels.Find() == nil {
		realPixels.Call(^uintptr(3)) // each screen's real pixels, or a scaled screen would come out blurred
	}
	base, err := os.UserHomeDir()
	if err != nil {
		base = os.TempDir()
	}
	home := filepath.Join(base, "BlackBoxReader")
	me = &app{home: home, log: diary{dir: filepath.Join(home, "log")}}
	if old, err := filepath.Glob(filepath.Join(me.log.dir, "*.png")); err == nil {
		me.log.pictures = len(old)
	}
	args := os.Args[1:]
	if len(args) == 0 {
		args = fromName(os.Args[0])
	}
	if len(args) > 0 {
		say, err := me.obey(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			me.log.add(time.Now(), strings.Join(args, " ")+": "+err.Error(), reading0, 0, nil)
			os.Exit(1)
		}
		fmt.Println(say)
		return
	}
	dc, _, _ := getDC.Call(0)
	dpi, _, _ := getDeviceCaps.Call(dc, 88)
	releaseDC.Call(0, dc)
	me.canvas.Scale = max(1, float64(dpi)/96)

	arrow, _, _ := loadCursor.Call(0, 32512)
	class := struct {
		size, style                 uint32
		proc                        uintptr
		clsExtra, wndExtra          int32
		module, icon, cursor, brush uintptr
		menu                        uintptr
		name                        *uint16
		small                       uintptr
	}{proc: syscall.NewCallback(wndProc), cursor: arrow, name: utf("BlackBoxReader")}
	class.size = uint32(unsafe.Sizeof(class))
	registerClass.Call(uintptr(unsafe.Pointer(&class)))
	const style, onTop = 0x10CA0000, 0x8 // a title bar with close and minimize, shown, and it stays in front of the game
	r := rect{0, 0, int32(viewW * me.canvas.Scale), int32(viewH * me.canvas.Scale)}
	adjustRect.Call(uintptr(unsafe.Pointer(&r)), style, 0, onTop)
	h, _, err := createWindow.Call(onTop, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(utf("Black box reader 0.6"))), style, 60, 60, uintptr(r.r-r.l), uintptr(r.b-r.t), 0, 0, 0, 0)
	if h == 0 {
		messageBox.Call(0, uintptr(unsafe.Pointer(utf("The window couldn't open: "+err.Error()))), uintptr(unsafe.Pointer(class.name)), 0)
		return
	}
	me.hwnd = h
	go me.watch()
	var m [8]uint64 // a MSG is 48 bytes
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
