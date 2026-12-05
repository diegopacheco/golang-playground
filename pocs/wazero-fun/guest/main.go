package main

import (
	"strings"
	"unsafe"
)

var buffers = map[uint32][]byte{}

//go:wasmimport env log
func hostLog(ptr unsafe.Pointer, size uint32)

//go:wasmexport add
func add(a, b int32) int32 {
	return a + b
}

//go:wasmexport alloc
func alloc(size uint32) uint32 {
	buf := make([]byte, size)
	return keep(buf)
}

//go:wasmexport free
func free(ptr uint32) {
	delete(buffers, ptr)
}

//go:wasmexport greet
func greet(ptr, size uint32) uint64 {
	name := string(buffers[ptr][:size])
	message := "hello " + strings.ToUpper(name) + " from go wasm"
	log("greet called with " + name)
	out := []byte(message)
	return uint64(keep(out))<<32 | uint64(len(out))
}

func keep(buf []byte) uint32 {
	if len(buf) == 0 {
		buf = make([]byte, 1)
	}
	ptr := uint32(uintptr(unsafe.Pointer(unsafe.SliceData(buf))))
	buffers[ptr] = buf
	return ptr
}

func log(message string) {
	hostLog(unsafe.Pointer(unsafe.StringData(message)), uint32(len(message)))
}

func main() {}
