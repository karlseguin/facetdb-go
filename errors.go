package facetdb

/*
#include <facetdb.h>
*/
import "C"

// An error from facetdb, identified by its name (the C API's error codes
// aren't stable between builds). Compare with errors.Is and the Err values:
// errors.Is(err, facetdb.ErrUnknownSortField). Errors without an Err value
// are still *Error.
type Error struct {
	Name string
}

func (e *Error) Error() string {
	return "facetdb: " + e.Name
}

func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Name == e.Name
}

var (
	// The DB or Changes was closed.
	ErrClosed = &Error{Name: "Closed"}

	// A facet's name and value are too long together (64KB).
	ErrFacetTooLong = &Error{Name: "FacetTooLong"}
	ErrNameTooLong  = &Error{Name: "NameTooLong"}
	// A sort field's value isn't a number.
	ErrInvalidSortValue = &Error{Name: "InvalidSortValue"}
	// The Query.Sort isn't one of Config.SortFields.
	ErrUnknownSortField = &Error{Name: "UnknownSortField"}
	// A FacetRequest asked for an isolated facet's values (see Config.Isolated).
	ErrIsolatedFacet          = &Error{Name: "IsolatedFacet"}
	ErrInvalidIsolatedPattern = &Error{Name: "InvalidIsolatedPattern"}
	ErrInvalidHierarchy       = &Error{Name: "InvalidHierarchy"}
	// An empty facet name, which is reserved for the text index when there
	// are Config.TextFields.
	ErrInvalidFacetName = &Error{Name: "InvalidFacetName"}
	// With Config.TextFields, HierarchySep must be 0 or an ASCII byte from
	// 0x03 to 0x7F that isn't a letter or a digit.
	ErrInvalidHierarchySep = &Error{Name: "InvalidHierarchySep"}
	// More than 127 Config.TextFields.
	ErrTooManyTextFields = &Error{Name: "TooManyTextFields"}
	// An empty, repeated or overlapping name in Config.TextFields,
	// TextCategories or TextAttributes, or categories or attributes without
	// text fields.
	ErrInvalidTextFields = &Error{Name: "InvalidTextFields"}
	// A Query.Text on a database without Config.TextFields.
	ErrNoTextFields  = &Error{Name: "NoTextFields"}
	ErrPatchTooLarge = &Error{Name: "PatchTooLarge"}
	// A document's facets are more than 4GB together.
	ErrDocumentTooLarge = &Error{Name: "DocumentTooLarge"}

	// A payload longer than MaxPayloadLen.
	ErrPayloadTooLong = &Error{Name: "PayloadTooLong"}
	// A payload that isn't JSON, with PayloadJSONChecked.
	ErrInvalidJSON = &Error{Name: "InvalidJson"}
	// Query.Payloads with Query.JSON, on a PayloadBytes database.
	ErrPayloadsNotJSON    = &Error{Name: "PayloadsNotJson"}
	ErrInvalidPayloadMode = &Error{Name: "InvalidPayloadMode"}
	// A result's payloads, or its Query.JSON, would be more than 2GB.
	ErrResultTooLarge = &Error{Name: "ResultTooLarge"}

	// An empty key.
	ErrInvalidKey = &Error{Name: "InvalidKey"}
	// A key longer than MaxKeyLen.
	ErrKeyTooLong = &Error{Name: "KeyTooLong"}
	// An id function on an IDMapped database, or a key one on an IDRaw one.
	ErrWrongIDMode = &Error{Name: "WrongIdMode"}
	// The database was created with another Config.IDMode.
	ErrIDModeMismatch = &Error{Name: "IdModeMismatch"}

	// The database was written by an incompatible facetdb version.
	ErrUnsupportedFormat   = &Error{Name: "UnsupportedFormat"}
	ErrInvalidData         = &Error{Name: "InvalidData"}
	ErrStorageLocked       = &Error{Name: "StorageLocked"}
	ErrStorageFull         = &Error{Name: "StorageFull"}
	ErrStorageIO           = &Error{Name: "StorageIO"}
	ErrStorageCorrupted    = &Error{Name: "StorageCorrupted"}
	ErrStorageCantOpen     = &Error{Name: "StorageCantOpen"}
	ErrStorageNotADatabase = &Error{Name: "StorageNotADatabase"}
	ErrOutOfMemory         = &Error{Name: "OutOfMemory"}
)

var known = map[string]*Error{}

func init() {
	for _, e := range []*Error{
		ErrFacetTooLong, ErrNameTooLong, ErrInvalidSortValue, ErrUnknownSortField,
		ErrIsolatedFacet, ErrInvalidIsolatedPattern, ErrInvalidHierarchy, ErrPatchTooLarge,
		ErrInvalidFacetName, ErrInvalidHierarchySep, ErrTooManyTextFields, ErrNoTextFields,
		ErrInvalidTextFields, ErrDocumentTooLarge,
		ErrPayloadTooLong, ErrInvalidJSON, ErrPayloadsNotJSON, ErrInvalidPayloadMode, ErrResultTooLarge,
		ErrInvalidKey, ErrKeyTooLong, ErrWrongIDMode, ErrIDModeMismatch,
		ErrUnsupportedFormat, ErrInvalidData, ErrStorageLocked, ErrStorageFull,
		ErrStorageIO, ErrStorageCorrupted, ErrStorageCantOpen, ErrStorageNotADatabase,
		ErrOutOfMemory,
	} {
		known[e.Name] = e
	}
}

func check(rc C.int) error {
	if rc == 0 {
		return nil
	}
	name := C.GoString(C.facetdb_error_name(rc))
	if e, ok := known[name]; ok {
		return e
	}
	return &Error{Name: name}
}
