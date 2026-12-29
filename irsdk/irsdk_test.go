package irsdk

import (
	"encoding/binary"
	"math"
	"testing"
)

func made() []byte {
	mem := make([]byte, 400)
	put := func(at, v int) { binary.LittleEndian.PutUint32(mem[at:], uint32(int32(v))) }
	const vars, buf = headerLen, headerLen + varHeaderLen
	for at, v := range map[int]int{0: 2, 4: 1, 24: 1, 28: vars, 32: 1, 36: 8, 48: 7, 52: buf, vars: Float, vars + 4: 4, vars + 8: 1} {
		put(at, v)
	}
	copy(mem[vars+16:], "FrameRate")
	put(buf+4, int(math.Float32bits(143.5)))
	return mem
}

func TestRead(t *testing.T) {
	f, err := Read(made())
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := f.Num("FrameRate", 0); !ok || n != 143.5 || f.Tick != 7 {
		t.Errorf("got %v %v, tick %d", n, ok, f.Tick)
	}
	if _, ok := f.Num("Nothing", 0); ok {
		t.Error("read a variable that isn't there")
	}
}

func TestDamaged(t *testing.T) {
	for at := 0; at < headerLen+varHeaderLen; at += 4 {
		for _, v := range []uint32{0, 1 << 20, 1<<31 - 1, 1 << 31, ^uint32(0)} {
			mem := made()
			binary.LittleEndian.PutUint32(mem[at:], v)
			if f, err := Read(mem); err == nil {
				f.Num("FrameRate", 0)
			}
		}
	}
	for n := range 300 {
		Read(made()[:n])
	}
}
