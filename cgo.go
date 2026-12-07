package facetdb

/*
#include <facetdb.h>
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// What one call passes to C. The C API only reads its arguments during the
// call, so Go memory can be passed, but cgo forbids C from seeing Go memory
// that holds Go pointers unless what they point to is pinned. A call's strings
// are copied into one buffer so it pins a few objects, not every string.
//
// Must not be copied after init.
type args struct {
	pinner runtime.Pinner
	buf    []byte
}

// size is the total length of the strings str and cstr will be given (cstr
// counts one more byte for the terminator).
func (a *args) init(size int) {
	if size > 0 {
		a.buf = make([]byte, 0, size)
		a.pinner.Pin(unsafe.SliceData(a.buf))
	}
}

func (a *args) str(s string) C.facetdb_string {
	if len(s) == 0 {
		return C.facetdb_string{}
	}
	start := a.append(s)
	return C.facetdb_string{len: C.uint32_t(len(s)), ptr: (*C.char)(unsafe.Pointer(&a.buf[start]))}
}

func (a *args) strs(list []string) []C.facetdb_string {
	out := make([]C.facetdb_string, len(list))
	for i, s := range list {
		out[i] = a.str(s)
	}
	return out
}

// A null-terminated copy.
func (a *args) cstr(s string) *C.char {
	start := a.append(s)
	a.buf = append(a.buf, 0)
	return (*C.char)(unsafe.Pointer(&a.buf[start]))
}

func (a *args) append(s string) int {
	start := len(a.buf)
	if start+len(s) > cap(a.buf) {
		// growing would move what earlier strings point to
		panic("facetdb: args buffer too small")
	}
	a.buf = append(a.buf, s...)
	return start
}

// Facets are passed directly to C, so only their strings need pinning.
func (a *args) facets(facets []Facet) (*C.facetdb_facet, C.uint32_t) {
	if len(facets) == 0 {
		return nil, 0
	}
	cf := make([]C.facetdb_facet, len(facets))
	for i, f := range facets {
		cf[i] = C.facetdb_facet{name: a.str(f.Name), value: a.str(f.Value)}
	}
	return &cf[0], C.uint32_t(len(cf))
}

// A payload is passed as it is, pinned rather than copied: it can be big.
// nil is C's NULL.
func (a *args) payload(p []byte) *C.facetdb_string {
	if p == nil {
		return nil
	}
	s := &C.facetdb_string{len: C.uint32_t(len(p))}
	if len(p) > 0 {
		a.pinner.Pin(&p[0])
		s.ptr = (*C.char)(unsafe.Pointer(&p[0]))
	}
	return s
}

func facetsSize(facets []Facet) int {
	n := 0
	for _, f := range facets {
		n += len(f.Name) + len(f.Value)
	}
	return n
}

// An array referenced from another struct passed to C.
func pin[T any](a *args, s []T) *T {
	if len(s) == 0 {
		return nil
	}
	a.pinner.Pin(&s[0])
	return &s[0]
}

func cbool(b bool) C.uint8_t {
	if b {
		return 1
	}
	return 0
}

func goString(s C.facetdb_string) string {
	if s.len == 0 {
		return ""
	}
	return C.GoStringN(s.ptr, C.int(s.len))
}
