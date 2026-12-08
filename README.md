# facetdb-go

Go binding for [facetdb](https://www.github.com/karlseguin/facetdb), a faceted search index. Documentation at https://www.facetdb.net/library/go/.

```go
db, err := facetdb.Open(facetdb.Config{
	Path:         "shop.db",
	HierarchySep: '/',
	SortFields:   []string{"price"},
})
if err != nil {
	return err
}
defer db.Close()

db.Insert(1, []facetdb.Facet{{"category", "tea/green"}, {"brand", "acme"}, {"price", "12.5"}}, nil)
db.Update() // changes are visible to queries once applied

r, err := db.Query(facetdb.Query{
	Limit:   20,
	Sort:    "price",
	Clauses: []facetdb.Clause{{Name: "category", Values: []string{"tea"}}},
	Facets:  []facetdb.FacetRequest{{Name: "brand", MinCount: 1, ByCount: true}},
})
```

### Full text search

Text to search is added like any other facet: `TextFields` names the facets
that hold it. The first is the title, what the document is called, which ranks
higher than the other fields. The values of `TextCategories` and
`TextAttributes` are searched as words that say what a document is, or
describe it:

```go
db, err := facetdb.Open(facetdb.Config{
	Path:           "shop.db",
	HierarchySep:   '/',
	TextFields:     []string{"name"},
	TextCategories: []string{"category"},
	TextAttributes: []string{"diet", "ingredient"},
})

db.Insert(1, []facetdb.Facet{{"name", "Heineken Lager"}, {"category", "alcohol/beer"}}, nil)
db.Insert(2, []facetdb.Facet{{"name", "Non-Alcoholic Beer"}, {"category", "beverages/alcohol-free"}}, nil)
db.Update()

// [1]: lager is alcohol (its category says so), non-alcoholic beer isn't
r, err := db.Query(facetdb.Query{Text: "alcohol", Limit: 20})
```

`Query.Text` works with clauses, facets, sorting and paging. Results that match
every word come first, then those that are what the query names, then the best
matches (or, with `Sort`, its order). When no document has every word, the
result has those that match some and `Result.Partial` is set.

### Payloads

A document can have a payload: bytes stored with it (the last argument of
`Insert` and `Patch`), which queries return instead of only ids. With a JSON
`PayloadMode`, a query can also return the whole result as one JSON object, to
send as it is:

```go
db, err := facetdb.Open(facetdb.Config{Path: "shop.db", PayloadMode: facetdb.PayloadJSON})

db.Insert(1, []facetdb.Facet{{"category", "tea"}}, []byte(`{"name":"Sencha","price":12.5}`))
db.Update()

r, err := db.Query(facetdb.Query{Limit: 20, Payloads: true})
// r.Payloads[0] is {"name":"Sencha","price":12.5}

r, err = db.Query(facetdb.Query{Limit: 20, Payloads: true, JSON: true})
// r.JSON is {"total":1,...,"results":[{"name":"Sencha","price":12.5}],"facets":[]}
```

A `Patch` with a nil payload keeps the document's, and an empty one
(`[]byte{}`) removes it. `PayloadJSONChecked` rejects a payload that isn't
JSON (`ErrInvalidJSON`). Payloads are read after the query, so one can be
newer than `Result.Generation`, or missing (nil) when the document was deleted
since.

Use `db.Changes()` to commit many changes at once, and `Config{IDMode: facetdb.IDMapped}`
with `InsertKey`/`PatchKey`/`DeleteKey` for string keys instead of `uint32` ids.
Errors are compared with `errors.Is(err, facetdb.ErrUnknownSortField)`.

## Building

The package links `libfacetdb.a` statically, so programs using it are a single
binary. The libraries are committed in `lib/<goos>_<goarch>/`, so `go get`
needs nothing else. They're the facetdb release named in `FACETDB_VERSION`. To
change them:

```sh
scripts/build-lib                    # download FACETDB_VERSION's release (needs curl)
scripts/build-lib --local            # build ../facetdb, ReleaseFast (needs zig and llvm-objcopy)
scripts/build-lib --local ~/src/facetdb -Doptimize=Debug
```

It also copies the header into `include/` and writes `libversion.go`, the
release (or `local`) and the libraries' checksum as the exported `LibVersion`. Go doesn't notice a changed library otherwise: a program built
again to the same path would keep linking the old one.
Only `facetdb_*` symbols are global in the archive, so a program can also link
its own SQLite (e.g. mattn/go-sqlite3).

It's built for linux/amd64, linux/arm64, darwin/amd64 and darwin/arm64.
