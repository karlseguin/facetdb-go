// Package facetdb is a Go binding for facetdb, a faceted search index.
//
// It links libfacetdb.a statically: build it with scripts/build-lib, which
// puts it in lib/<goos>_<goarch>/.
//
// Changes (Insert, Patch, Delete, ...) are queued and become visible to
// queries once Update applies them.
//
// A DB can be used from multiple goroutines, but nothing may be using it when
// it's closed.
package facetdb

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo linux,amd64 LDFLAGS: ${SRCDIR}/lib/linux_amd64/libfacetdb.a
#cgo linux,arm64 LDFLAGS: ${SRCDIR}/lib/linux_arm64/libfacetdb.a
#cgo darwin,amd64 LDFLAGS: ${SRCDIR}/lib/darwin_amd64/libfacetdb.a
#cgo darwin,arm64 LDFLAGS: ${SRCDIR}/lib/darwin_arm64/libfacetdb.a
#include <stdlib.h>
#include <facetdb.h>
*/
import "C"

import (
	"unsafe"
)

// The longest key of an IDMapped database, in bytes.
const MaxKeyLen = C.FACETDB_MAX_KEY_LEN

// How documents are identified. It's fixed when the database is created:
// opening it with another mode fails with ErrIDModeMismatch.
type IDMode uint8

const (
	// The document id is a uint32 (Insert, Patch and Delete). Best for dense
	// ids, since holes cost memory.
	IDRaw IDMode = C.FACETDB_ID_RAW
	// Documents are identified by an opaque key of 1 to MaxKeyLen bytes
	// (InsertKey, PatchKey and DeleteKey), mapped to a dense internal id that's
	// reused once the document is deleted. Results have Keys instead of Docs.
	IDMapped IDMode = C.FACETDB_ID_MAPPED
)

// The longest payload, in bytes.
const MaxPayloadLen = C.FACETDB_MAX_PAYLOAD_LEN

// Config.PayloadCacheSize when it's 0: 64MB.
const DefaultPayloadCacheSize = C.FACETDB_DEFAULT_PAYLOAD_CACHE_SIZE

// What a document's payload is. It isn't stored: it only decides what writes
// check and whether queries can return payloads in JSON.
type PayloadMode uint8

const (
	// Any bytes.
	PayloadBytes PayloadMode = C.FACETDB_PAYLOAD_BYTES
	// JSON, which the caller guarantees: it isn't checked. Queries can return
	// payloads in JSON (Query.JSON).
	PayloadJSON PayloadMode = C.FACETDB_PAYLOAD_JSON
	// JSON, checked when a change is queued (ErrInvalidJSON). Only what's
	// written in this mode: a payload written before, in another one, is
	// returned as it is.
	PayloadJSONChecked PayloadMode = C.FACETDB_PAYLOAD_JSON_CHECKED
)

// How durable a committed change is.
type Sync uint8

const (
	// Survives the process crashing. If the OS crashes (or the power fails)
	// the last commits can be lost, but the database is never corrupted.
	SyncNormal Sync = C.FACETDB_SYNC_NORMAL
	// Every commit is fsync'd, so nothing committed is ever lost. Use Changes
	// to commit many changes with one fsync.
	SyncFull Sync = C.FACETDB_SYNC_FULL
)

type Config struct {
	// The SQLite database file, created if missing.
	Path string
	// 0 for none. '/' makes "tea/green" a child of "tea".
	HierarchySep byte
	// Facets with these names aren't indexed as sets: their value is numeric
	// and queries can sort by them.
	SortFields []string
	// Facets whose name matches one of these can be filtered on, but not
	// counted: asking for their values fails with ErrIsolatedFacet. They don't
	// slow down counting other facets. A pattern is a name, or a prefix ending
	// with '*' ("fav:*").
	Isolated []string
	// Full text search (Query.Text). Facets with these names are text to
	// search, not sets. Like a sort field, a document has one value per field
	// (adding one replaces it). The first is the title: what the document is
	// called. It ranks higher than the other fields: a word found in it counts
	// twice as much, a title with the query's words together, in order, ranks
	// first, and a shorter title ranks a little higher. HierarchySep must be 0
	// or an ASCII byte from 0x03 to 0x7F that isn't a letter or a digit. At
	// most 127 fields. A text field can't be empty, repeated, a sort field or
	// one of TextCategories and TextAttributes. Those can't be empty, repeated,
	// in both lists, sort fields, or given without text fields
	// (ErrInvalidTextFields). With text fields, the empty facet name is
	// reserved for the text index.
	TextFields []string
	// Facets whose values (e.g. "category:alcohol/wine") name what a document
	// is. Text that names one finds its documents, and ranks those that are
	// what the query names first: "beer" is beer, not root beer.
	TextCategories []string
	// Facets whose values describe a document ("ingredient:chicken",
	// "diet:vegan"). Text that names one finds its documents too.
	TextAttributes []string
	IDMode         IDMode
	Sync           Sync
	PayloadMode    PayloadMode
	// The most memory, in bytes, that recently returned payloads are kept in,
	// so that queries don't read them from SQLite again. 0 for
	// DefaultPayloadCacheSize, negative for no cache. An update only drops the
	// payloads it changes.
	PayloadCacheSize int64
}

type Facet struct {
	Name  string
	Value string
}

// Values within a clause are OR'd, clauses are AND'd.
type Clause struct {
	Name   string
	Values []string
}

// Asks for the counts of a facet's values: the children of Parent, or the
// facet's top level when Parent is empty.
type FacetRequest struct {
	Name   string
	Parent string
	// 0 for every value
	Limit uint32
	// Values with fewer documents are left out. 0 includes empty values.
	MinCount uint32
	// Highest count first (then by name), instead of by name.
	ByCount bool
	// Count with the query's clause for this facet applied. By default counts
	// are disjunctive: as if the query had no clause for this facet.
	Conjunctive bool
}

type Query struct {
	Limit  uint32 // 0 to only get the total and the facets
	Offset uint32
	// One of Config.SortFields, "" for document id order. Ties are in
	// document id order (with IDMapped, the internal ids': not the keys').
	Sort    string
	Desc    bool
	Clauses []Clause
	Facets  []FacetRequest
	// Full text search. Only documents that match every word (or, when the
	// clauses leave none of those, any word: Result.Partial), as if it were
	// another clause. Ranked:
	// documents matching every word first, then those that are what the query
	// names, then the best matches (or, with a Sort, in its order). Text
	// without words to search for ("the") is ignored. Without
	// Config.TextFields, it fails with ErrNoTextFields.
	Text string
	// Result.Payloads too.
	Payloads bool
	// Result.JSON too: the whole result as one JSON object, to send as is:
	//   {"total":2,"generation":7,"partial":false,"text_ignored":false,
	//    "results":[...],
	//    "facets":[{"name":"category","parent":"","values":[
	//      {"value":"tea","count":2,"has_children":true}]}]}
	// results are the ids (numbers) or keys (strings) or, with Payloads, the
	// payloads as they are (null for a document without one), which needs a
	// JSON Config.PayloadMode (ErrPayloadsNotJSON). facets are in the order of
	// Query.Facets. Invalid UTF-8 in keys and facets becomes U+FFFD.
	JSON bool
}

type Value struct {
	Value       string
	Count       uint32
	HasChildren bool
}

type Panel struct {
	Name   string
	Parent string
	Values []Value
}

type Result struct {
	Total      uint32   // number of matching documents
	Generation uint64   // identifies the snapshot the query ran on
	Docs       []uint32 // with IDRaw
	Keys       []string // with IDMapped
	Panels     []Panel  // one per Query.Facets, in the same order
	// No document matched every word of Query.Text, these match some of them
	Partial bool
	// Query.Text had no words to search for ("the", "a"): it was ignored, as
	// if there was no text
	TextIgnored bool
	// With Query.Payloads: one per doc or key, nil for a document without
	// one. Payloads are read after the query: an update since Generation can
	// make one newer, or missing.
	Payloads [][]byte
	// With Query.JSON
	JSON []byte
}

type Child struct {
	Name  string
	Value string
	Count uint64
}

type DB struct {
	ptr *C.facetdb_database
}

func Open(config Config) (*DB, error) {
	lists := [][]string{config.SortFields, config.Isolated, config.TextFields, config.TextCategories, config.TextAttributes}
	size := len(config.Path)
	for _, list := range lists {
		for _, s := range list {
			size += len(s)
		}
	}

	var a args
	defer a.pinner.Unpin()
	a.init(size)

	sortFields := a.strs(config.SortFields)
	isolated := a.strs(config.Isolated)
	textFields := a.strs(config.TextFields)
	textCategories := a.strs(config.TextCategories)
	textAttributes := a.strs(config.TextAttributes)

	c := C.facetdb_config{
		db_path:             a.str(config.Path),
		hierarchy_sep:       C.char(config.HierarchySep),
		sort_fields:         pin(&a, sortFields),
		sort_fields_len:     C.uint32_t(len(sortFields)),
		isolated:            pin(&a, isolated),
		isolated_len:        C.uint32_t(len(isolated)),
		text_fields:         pin(&a, textFields),
		text_fields_len:     C.uint32_t(len(textFields)),
		text_categories:     pin(&a, textCategories),
		text_categories_len: C.uint32_t(len(textCategories)),
		text_attributes:     pin(&a, textAttributes),
		text_attributes_len: C.uint32_t(len(textAttributes)),
		id_mode:             C.uint8_t(config.IDMode),
		sync:                C.uint8_t(config.Sync),
		payload_mode:        C.uint8_t(config.PayloadMode),
		payload_cache_size:  C.int64_t(config.PayloadCacheSize),
	}
	var ptr *C.facetdb_database
	if err := check(C.facetdb_open(&c, &ptr)); err != nil {
		return nil, err
	}
	return &DB{ptr: ptr}, nil
}

// Nothing may be using the database, and every Changes must be closed. Using
// it afterwards fails with ErrClosed.
func (db *DB) Close() error {
	if db.ptr != nil {
		C.facetdb_close(db.ptr)
		db.ptr = nil
	}
	return nil
}

// Queues the document, replacing what it had. A document without facets is
// deleted. A nil or empty payload means it has none.
func (db *DB) Insert(id uint32, facets []Facet, payload []byte) error {
	if db.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(facetsSize(facets))
	f, n := a.facets(facets)
	return check(C.facetdb_insert(db.ptr, C.uint32_t(id), f, n, a.payload(payload)))
}

// Queues changes to the document's facets. Removes are applied first, and a
// remove with an empty Value removes every value of that facet. A sort field
// or a text field has one value, so adding one replaces the old one. If the
// document doesn't exist it's created; if it has no facets left it's deleted,
// payload included. A nil payload keeps the document's, an empty non-nil one
// ([]byte{}) removes it.
func (db *DB) Patch(id uint32, add, remove []Facet, payload []byte) error {
	if db.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(facetsSize(add) + facetsSize(remove))
	af, an := a.facets(add)
	rf, rn := a.facets(remove)
	return check(C.facetdb_patch(db.ptr, C.uint32_t(id), af, an, rf, rn, a.payload(payload)))
}

func (db *DB) Delete(id uint32) error {
	if db.ptr == nil {
		return ErrClosed
	}
	return check(C.facetdb_delete(db.ptr, C.uint32_t(id)))
}

// Insert, for IDMapped.
func (db *DB) InsertKey(key string, facets []Facet, payload []byte) error {
	if db.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key) + facetsSize(facets))
	k := a.str(key)
	f, n := a.facets(facets)
	return check(C.facetdb_insert_key(db.ptr, k, f, n, a.payload(payload)))
}

// Patch, for IDMapped.
func (db *DB) PatchKey(key string, add, remove []Facet, payload []byte) error {
	if db.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key) + facetsSize(add) + facetsSize(remove))
	k := a.str(key)
	af, an := a.facets(add)
	rf, rn := a.facets(remove)
	return check(C.facetdb_patch_key(db.ptr, k, af, an, rf, rn, a.payload(payload)))
}

// Delete, for IDMapped.
func (db *DB) DeleteKey(key string) error {
	if db.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key))
	return check(C.facetdb_delete_key(db.ptr, a.str(key)))
}

// Applies everything queued and publishes a new snapshot for queries.
func (db *DB) Update() error {
	if db.ptr == nil {
		return ErrClosed
	}
	return check(C.facetdb_update(db.ptr))
}

func (db *DB) Query(q Query) (*Result, error) {
	if db.ptr == nil {
		return nil, ErrClosed
	}

	size, values := len(q.Sort)+len(q.Text), 0
	for _, c := range q.Clauses {
		size += len(c.Name)
		values += len(c.Values)
		for _, v := range c.Values {
			size += len(v)
		}
	}
	for _, f := range q.Facets {
		size += len(f.Name) + len(f.Parent)
	}

	var a args
	defer a.pinner.Unpin()
	a.init(size)

	// every clause's values, in one array
	all := make([]C.facetdb_string, 0, values)
	clauses := make([]C.facetdb_clause, len(q.Clauses))
	for i, c := range q.Clauses {
		start := len(all)
		for _, v := range c.Values {
			all = append(all, a.str(v))
		}
		clauses[i] = C.facetdb_clause{name: a.str(c.Name), values_len: C.uint32_t(len(c.Values))}
		if len(c.Values) > 0 {
			clauses[i].values = &all[start]
		}
	}
	if len(all) > 0 {
		a.pinner.Pin(&all[0])
	}

	facets := make([]C.facetdb_facet_request, len(q.Facets))
	for i, f := range q.Facets {
		facets[i] = C.facetdb_facet_request{
			name:        a.str(f.Name),
			parent:      a.str(f.Parent),
			limit:       C.uint32_t(f.Limit),
			min_count:   C.uint32_t(f.MinCount),
			order:       C.FACETDB_ORDER_NAME,
			conjunctive: cbool(f.Conjunctive),
		}
		if f.ByCount {
			facets[i].order = C.FACETDB_ORDER_COUNT
		}
	}

	cq := C.facetdb_query{
		limit:       C.uint32_t(q.Limit),
		offset:      C.uint32_t(q.Offset),
		sort_field:  a.str(q.Sort),
		sort_desc:   cbool(q.Desc),
		clauses:     pin(&a, clauses),
		clauses_len: C.uint32_t(len(clauses)),
		facets:      pin(&a, facets),
		facets_len:  C.uint32_t(len(facets)),
		text:        a.str(q.Text),
		results:     C.FACETDB_RESULTS_IDS,
		format:      C.FACETDB_FORMAT_STRUCT,
	}
	if q.Payloads {
		cq.results = C.FACETDB_RESULTS_PAYLOADS
	}
	if q.JSON {
		cq.format = C.FACETDB_FORMAT_JSON
	}

	var cr C.facetdb_result
	if err := check(C.facetdb_query_run(db.ptr, &cq, &cr)); err != nil {
		return nil, err
	}
	defer C.facetdb_result_free(&cr)

	// Copied, so the result can be freed (and its snapshot released) now.
	result := &Result{
		Total:       uint32(cr.total),
		Generation:  uint64(cr.generation),
		Panels:      make([]Panel, cr.panels_len),
		Partial:     cr.partial != 0,
		TextIgnored: cr.text_ignored != 0,
	}
	if cr.docs_len > 0 {
		result.Docs = make([]uint32, cr.docs_len)
		copy(result.Docs, unsafe.Slice((*uint32)(unsafe.Pointer(cr.docs)), cr.docs_len))
	}
	if cr.keys_len > 0 {
		result.Keys = make([]string, cr.keys_len)
		for i, k := range unsafe.Slice(cr.keys, cr.keys_len) {
			result.Keys[i] = goString(k)
		}
	}
	if cr.payloads_len > 0 {
		result.Payloads = make([][]byte, cr.payloads_len)
		for i, p := range unsafe.Slice(cr.payloads, cr.payloads_len) {
			if p.len > 0 {
				result.Payloads[i] = C.GoBytes(unsafe.Pointer(p.ptr), C.int(p.len))
			}
		}
	}
	if q.JSON {
		result.JSON = C.GoBytes(unsafe.Pointer(cr.json.ptr), C.int(cr.json.len))
	}
	if cr.panels_len > 0 {
		for i, cp := range unsafe.Slice(cr.panels, cr.panels_len) {
			panel := Panel{Name: goString(cp.name), Parent: goString(cp.parent), Values: make([]Value, cp.values_len)}
			if cp.values_len > 0 {
				for j, cv := range unsafe.Slice(cp.values, cp.values_len) {
					panel.Values[j] = Value{Value: goString(cv.value), Count: uint32(cv.count), HasChildren: cv.has_children != 0}
				}
			}
			result.Panels[i] = panel
		}
	}
	return result, nil
}

// The direct children of a facet value, sorted by name, with how many
// documents have each. An empty value is the facet's top level.
func (db *DB) Children(name, value string) ([]Child, error) {
	if db.ptr == nil {
		return nil, ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(name) + len(value))

	var cc C.facetdb_children_result
	if err := check(C.facetdb_children(db.ptr, a.str(name), a.str(value), &cc)); err != nil {
		return nil, err
	}
	defer C.facetdb_children_free(&cc)

	children := make([]Child, cc.len)
	if cc.len > 0 {
		for i, c := range unsafe.Slice(cc.children, cc.len) {
			children[i] = Child{Name: goString(c.name), Value: goString(c.value), Count: uint64(c.count)}
		}
	}
	return children, nil
}
