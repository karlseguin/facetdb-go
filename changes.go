package facetdb

/*
#include <facetdb.h>
*/
import "C"

// A group of changes committed atomically, with one write (and with SyncFull,
// one fsync) for all of them. Each change is validated as it's added, like
// DB.Insert and friends do: one that fails isn't added, the others still are.
// Committed changes are visible once DB.Update applies them.
//
// A Changes isn't safe for concurrent use, and must be closed before the DB.
type Changes struct {
	ptr *C.facetdb_changes
}

func (db *DB) Changes() (*Changes, error) {
	if db.ptr == nil {
		return nil, ErrClosed
	}
	var ptr *C.facetdb_changes
	if err := check(C.facetdb_changes_new(db.ptr, &ptr)); err != nil {
		return nil, err
	}
	return &Changes{ptr: ptr}, nil
}

// Discards whatever wasn't committed.
func (c *Changes) Close() error {
	if c.ptr != nil {
		C.facetdb_changes_free(c.ptr)
		c.ptr = nil
	}
	return nil
}

// Queues them all in one commit. On success the Changes is empty and can be
// reused; on error nothing was committed.
func (c *Changes) Commit() error {
	if c.ptr == nil {
		return ErrClosed
	}
	return check(C.facetdb_changes_commit(c.ptr))
}

// See DB.Insert.
func (c *Changes) Insert(id uint32, facets []Facet, payload []byte) error {
	if c.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(facetsSize(facets))
	f, n := a.facets(facets)
	return check(C.facetdb_changes_insert(c.ptr, C.uint32_t(id), f, n, a.payload(payload)))
}

// See DB.Patch.
func (c *Changes) Patch(id uint32, add, remove []Facet, payload []byte) error {
	if c.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(facetsSize(add) + facetsSize(remove))
	af, an := a.facets(add)
	rf, rn := a.facets(remove)
	return check(C.facetdb_changes_patch(c.ptr, C.uint32_t(id), af, an, rf, rn, a.payload(payload)))
}

func (c *Changes) Delete(id uint32) error {
	if c.ptr == nil {
		return ErrClosed
	}
	return check(C.facetdb_changes_delete(c.ptr, C.uint32_t(id)))
}

// Insert, for IDMapped.
func (c *Changes) InsertKey(key string, facets []Facet, payload []byte) error {
	if c.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key) + facetsSize(facets))
	k := a.str(key)
	f, n := a.facets(facets)
	return check(C.facetdb_changes_insert_key(c.ptr, k, f, n, a.payload(payload)))
}

// Patch, for IDMapped.
func (c *Changes) PatchKey(key string, add, remove []Facet, payload []byte) error {
	if c.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key) + facetsSize(add) + facetsSize(remove))
	k := a.str(key)
	af, an := a.facets(add)
	rf, rn := a.facets(remove)
	return check(C.facetdb_changes_patch_key(c.ptr, k, af, an, rf, rn, a.payload(payload)))
}

// Delete, for IDMapped.
func (c *Changes) DeleteKey(key string) error {
	if c.ptr == nil {
		return ErrClosed
	}
	var a args
	defer a.pinner.Unpin()
	a.init(len(key))
	return check(C.facetdb_changes_delete_key(c.ptr, a.str(key)))
}
