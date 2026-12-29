// Package irsdk reads the live data iRacing shares with other programs on the same PC. It only ever reads.
//
// iRacing puts everything in one block of shared memory: a header, a list describing each variable, a text block about
// the session, and a few copies ("buffers") of the latest numbers. Layout: irsdk_defines.h in iRacing's SDK, checked
// against pyirsdk 1.3.8 (see irsdk_test.go).
package irsdk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

const (
	MapName = `Local\IRSDKMemMapFileName`

	headerLen    = 112 // the header with room for four buffers
	varHeaderLen = 144
	maxBufs      = 4
	maxVars      = 4096
)

// Kinds of variable, as iRacing numbers them.
const (
	Char = iota
	Bool
	Int
	Bits
	Float
	Double
)

var typeSize = [...]int{1, 1, 4, 4, 4, 8}

// ErrNotReady means iRacing isn't running a session yet, or was in the middle of writing. Try again shortly.
var ErrNotReady = errors.New("iRacing has no data to read yet")

// Var describes one variable.
type Var struct {
	Name, Desc, Unit string
	Type, Count      int // Type is one of the kinds above
	offset           int
}

// Frame is one moment of data.
type Frame struct {
	Tick          int
	SessionUpdate int
	vars          map[string]Var
	list          []Var
	buf           []byte
}

func i32(b []byte, at int) int { return int(int32(binary.LittleEndian.Uint32(b[at:]))) }

func text(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if utf8.Valid(b) {
		return string(b)
	}
	return latin1(b)
}

// latin1 is for the older sessions iRacing writes in Windows' Western European letters.
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// Read copies the newest complete set of numbers out of mem.
func Read(mem []byte) (*Frame, error) {
	if len(mem) < headerLen || i32(mem, 0) < 1 || i32(mem, 4)&1 == 0 {
		return nil, ErrNotReady
	}
	numVars, varAt, numBuf, bufLen := i32(mem, 24), i32(mem, 28), i32(mem, 32), i32(mem, 36)
	if numVars < 1 || numVars > maxVars || numBuf < 1 || numBuf > maxBufs || bufLen < 1 || bufLen > len(mem) ||
		varAt < headerLen || varAt > len(mem)-numVars*varHeaderLen {
		return nil, ErrNotReady
	}
	for try := 0; try < 3; try++ {
		best, tick := -1, -1
		for i := 0; i < numBuf; i++ {
			if t := i32(mem, 48+16*i); t > tick {
				best, tick = i, t
			}
		}
		if best < 0 {
			return nil, ErrNotReady
		}
		at := i32(mem, 48+16*best+4)
		if at < headerLen || at > len(mem)-bufLen {
			return nil, ErrNotReady
		}
		// iRacing's newer SDK (1.20) also marks when it starts writing a buffer. Older ones leave this empty.
		if b := i32(mem, 48+16*best+8); b != 0 && b != tick {
			continue
		}
		buf := append([]byte(nil), mem[at:at+bufLen]...)
		if b := i32(mem, 48+16*best+8); i32(mem, 48+16*best) != tick || b != 0 && b != tick {
			continue // overwritten while copying
		}
		f := &Frame{Tick: tick, SessionUpdate: i32(mem, 12), vars: make(map[string]Var, numVars), buf: buf}
		for i := 0; i < numVars; i++ {
			h := mem[varAt+i*varHeaderLen:][:varHeaderLen]
			v := Var{Type: i32(h, 0), offset: i32(h, 4), Count: i32(h, 8), Name: text(h[16:48]), Desc: text(h[48:112]), Unit: text(h[112:144])}
			if v.Type < 0 || v.Type >= len(typeSize) || v.Count < 1 || v.Count > bufLen || v.offset < 0 || v.offset > bufLen-v.Count*typeSize[v.Type] {
				continue
			}
			f.vars[v.Name] = v
			f.list = append(f.list, v)
		}
		return f, nil
	}
	return nil, ErrNotReady
}

// Num is element i of a variable. ok is false when iRacing doesn't share it, or it isn't a usable number.
func (f *Frame) Num(name string, i int) (n float64, ok bool) {
	v, found := f.vars[name]
	if !found || i < 0 || i >= v.Count {
		return 0, false
	}
	b := f.buf[v.offset+i*typeSize[v.Type]:]
	switch v.Type {
	case Char, Bool:
		n = float64(b[0])
	case Int:
		n = float64(int32(binary.LittleEndian.Uint32(b)))
	case Bits:
		n = float64(binary.LittleEndian.Uint32(b))
	case Float:
		n = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	case Double:
		n = math.Float64frombits(binary.LittleEndian.Uint64(b))
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}
