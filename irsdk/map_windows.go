package irsdk

import (
	"syscall"
	"unsafe"
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	openFileMapping = kernel32.NewProc("OpenFileMappingW")
)

const fileMapRead = 4

// Map is a read-only window onto iRacing's shared memory.
type Map struct {
	h    syscall.Handle
	addr uintptr
	Mem  []byte
}

// Open finds iRacing's shared memory. It fails when iRacing isn't running.
func Open() (*Map, error) {
	name, err := syscall.UTF16PtrFromString(MapName)
	if err != nil {
		return nil, err
	}
	h, _, err := openFileMapping.Call(fileMapRead, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, err
	}
	addr, err := syscall.MapViewOfFile(syscall.Handle(h), fileMapRead, 0, 0, 0)
	if err != nil {
		syscall.CloseHandle(syscall.Handle(h))
		return nil, err
	}
	// The size isn't stored anywhere we can trust, so ask Windows how much it mapped.
	var info struct {
		BaseAddress, AllocationBase uintptr
		AllocationProtect           uint32
		PartitionID                 uint16
		_                           uint16
		RegionSize                  uintptr
		State, Protect, Type        uint32
		_                           uint32
	}
	// It answers for one stretch of memory at a time, so keep going while the next stretch belongs to the same map.
	const committed = 0x1000
	query, size := kernel32.NewProc("VirtualQuery"), uintptr(0)
	for {
		n, _, e := query.Call(addr+size, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
		if n == 0 || info.AllocationBase != addr || info.State != committed {
			err = e
			break
		}
		size += info.RegionSize
	}
	if size == 0 {
		syscall.UnmapViewOfFile(addr)
		syscall.CloseHandle(syscall.Handle(h))
		return nil, err
	}
	return &Map{h: syscall.Handle(h), addr: addr, Mem: unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&addr))), int(size))}, nil
}

// Close lets go of the memory. Mem must not be used afterwards.
func (m *Map) Close() {
	m.Mem = nil
	syscall.UnmapViewOfFile(m.addr)
	syscall.CloseHandle(m.h)
}
