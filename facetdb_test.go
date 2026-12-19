package facetdb

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func open(t *testing.T, config Config) *DB {
	t.Helper()
	if config.Path == "" {
		config.Path = filepath.Join(t.TempDir(), "db")
	}
	db, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func expectErr(t *testing.T, err, expected error) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func query(t *testing.T, db *DB, q Query) *Result {
	t.Helper()
	r, err := db.Query(q)
	ok(t, err)
	return r
}

func TestRoundTrip(t *testing.T) {
	db := open(t, Config{HierarchySep: '/', SortFields: []string{"price"}})

	docs := map[uint32][]Facet{
		1: {{"category", "tea/green"}, {"brand", "a"}, {"price", "5"}},
		2: {{"category", "tea/black"}, {"brand", "b"}, {"price", "3"}},
		3: {{"category", "tea/green"}, {"brand", "b"}, {"price", "9"}},
		4: {{"category", "coffee"}, {"brand", "a"}, {"price", "1"}},
	}
	for id, facets := range docs {
		ok(t, db.Insert(id, facets, nil))
	}
	ok(t, db.Update())

	r := query(t, db, Query{
		Limit:   10,
		Sort:    "price",
		Desc:    true,
		Clauses: []Clause{{Name: "category", Values: []string{"tea"}}},
		Facets: []FacetRequest{
			{Name: "category", MinCount: 1},
			{Name: "category", Parent: "tea", MinCount: 1},
			{Name: "brand", MinCount: 1, ByCount: true},
		},
	})
	if r.Total != 3 || fmt.Sprint(r.Docs) != "[3 1 2]" || r.Keys != nil {
		t.Fatalf("total=%d docs=%v keys=%v", r.Total, r.Docs, r.Keys)
	}
	if got := fmt.Sprint(r.Panels); got != "[{category  [{coffee 1 false} {tea 3 true}]} {category tea [{tea/black 1 false} {tea/green 2 false}]} {brand  [{b 2 false} {a 1 false}]}]" {
		t.Fatal(got)
	}

	children, err := db.Children("category", "tea")
	ok(t, err)
	if got := fmt.Sprint(children); got != "[{category tea/black 1} {category tea/green 2}]" {
		t.Fatal(got)
	}

	ok(t, db.Delete(3))
	ok(t, db.Update())
	r = query(t, db, Query{Limit: 10})
	if r.Total != 3 || fmt.Sprint(r.Docs) != "[1 2 4]" {
		t.Fatalf("total=%d docs=%v", r.Total, r.Docs)
	}
}

func TestQueryOptions(t *testing.T) {
	db := open(t, Config{})
	for i := range uint32(10) {
		ok(t, db.Insert(i, []Facet{{"color", []string{"red", "blue"}[i%2]}, {"size", fmt.Sprint(i % 3)}}, nil))
	}
	ok(t, db.Update())

	r := query(t, db, Query{
		Limit:   2,
		Offset:  1,
		Clauses: []Clause{{Name: "color", Values: []string{"red"}}, {Name: "size", Values: []string{"0", "1"}}},
		Facets: []FacetRequest{
			{Name: "color"},
			{Name: "color", Conjunctive: true},
			{Name: "size", Limit: 1, ByCount: true},
		},
	})
	// red: 0 2 4 6 8, of which size 0 or 1: 0 4 6
	if r.Total != 3 || fmt.Sprint(r.Docs) != "[4 6]" {
		t.Fatalf("total=%d docs=%v", r.Total, r.Docs)
	}
	if got := fmt.Sprint(r.Panels); got != "[{color  [{blue 4 false} {red 3 false}]} {color  [{blue 0 false} {red 3 false}]} {size  [{0 2 false}]}]" {
		t.Fatal(got)
	}

	// totals and facets only
	r = query(t, db, Query{Facets: []FacetRequest{{Name: "color"}}})
	if r.Total != 10 || r.Docs != nil || len(r.Panels) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestPatch(t *testing.T) {
	db := open(t, Config{SortFields: []string{"price"}})
	ok(t, db.Insert(1, []Facet{{"tag", "a"}, {"tag", "b"}, {"price", "5"}}, nil))
	ok(t, db.Patch(1, []Facet{{"tag", "c"}, {"price", "7"}}, []Facet{{"tag", "a"}}, nil))
	ok(t, db.Patch(2, []Facet{{"tag", "c"}}, nil, nil)) // creates it
	ok(t, db.Update())

	r := query(t, db, Query{Limit: 10, Sort: "price", Facets: []FacetRequest{{Name: "tag", MinCount: 1}}})
	if fmt.Sprint(r.Docs) != "[1 2]" || fmt.Sprint(r.Panels[0].Values) != "[{b 1 false} {c 2 false}]" {
		t.Fatalf("docs=%v panels=%v", r.Docs, r.Panels)
	}

	// an empty value removes every value, no facets left deletes
	ok(t, db.Patch(1, nil, []Facet{{"tag", ""}, {"price", ""}}, nil))
	ok(t, db.Update())
	r = query(t, db, Query{Limit: 10})
	if fmt.Sprint(r.Docs) != "[2]" {
		t.Fatalf("docs=%v", r.Docs)
	}
}

func TestKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db := open(t, Config{Path: path, IDMode: IDMapped, SortFields: []string{"rank"}})

	ok(t, db.InsertKey("sku-b", []Facet{{"color", "red"}, {"rank", "2"}}, nil))
	ok(t, db.InsertKey("sku-a", []Facet{{"color", "red"}, {"rank", "1"}}, nil))
	ok(t, db.InsertKey("sku-c", []Facet{{"color", "blue"}, {"rank", "3"}}, nil))
	ok(t, db.PatchKey("sku-c", []Facet{{"color", "red"}}, []Facet{{"color", "blue"}}, nil))
	ok(t, db.DeleteKey("sku-b"))
	ok(t, db.Update())

	r := query(t, db, Query{Limit: 10, Sort: "rank", Desc: true, Clauses: []Clause{{Name: "color", Values: []string{"red"}}}})
	if r.Total != 2 || fmt.Sprint(r.Keys) != "[sku-c sku-a]" || r.Docs != nil {
		t.Fatalf("total=%d keys=%v docs=%v", r.Total, r.Keys, r.Docs)
	}

	expectErr(t, db.InsertKey("", []Facet{{"a", "b"}}, nil), ErrInvalidKey)
	expectErr(t, db.InsertKey(strings.Repeat("k", MaxKeyLen+1), []Facet{{"a", "b"}}, nil), ErrKeyTooLong)
	expectErr(t, db.Insert(1, []Facet{{"a", "b"}}, nil), ErrWrongIDMode)
	ok(t, db.InsertKey(strings.Repeat("k", MaxKeyLen), []Facet{{"a", "b"}}, nil))

	ok(t, db.Close())
	_, err := Open(Config{Path: path})
	expectErr(t, err, ErrIDModeMismatch)
}

func TestChanges(t *testing.T) {
	db := open(t, Config{Sync: SyncFull, SortFields: []string{"n"}})
	ok(t, db.Insert(9, []Facet{{"color", "red"}}, nil))
	ok(t, db.Update())

	changes, err := db.Changes()
	ok(t, err)
	defer changes.Close()

	for i := range uint32(5) {
		ok(t, changes.Insert(i, []Facet{{"color", "red"}, {"n", fmt.Sprint(i)}}, nil))
	}
	ok(t, changes.Patch(0, []Facet{{"color", "blue"}}, []Facet{{"color", "red"}}, nil))
	ok(t, changes.Delete(9))
	// a failed change isn't added, the others still are
	expectErr(t, changes.Insert(5, []Facet{{"n", "x"}}, nil), ErrInvalidSortValue)
	expectErr(t, changes.InsertKey("k", []Facet{{"a", "b"}}, nil), ErrWrongIDMode)

	// nothing until committed and updated
	ok(t, db.Update())
	if r := query(t, db, Query{Limit: 10}); fmt.Sprint(r.Docs) != "[9]" {
		t.Fatalf("docs=%v", r.Docs)
	}
	ok(t, changes.Commit())
	ok(t, db.Update())
	r := query(t, db, Query{Limit: 10, Clauses: []Clause{{Name: "color", Values: []string{"red"}}}})
	if fmt.Sprint(r.Docs) != "[1 2 3 4]" {
		t.Fatalf("docs=%v", r.Docs)
	}

	// reusable after a commit
	ok(t, changes.Delete(1))
	ok(t, changes.Commit())
	ok(t, db.Update())
	if r := query(t, db, Query{}); r.Total != 4 {
		t.Fatalf("total=%d", r.Total)
	}

	ok(t, changes.Close())
	expectErr(t, changes.Commit(), ErrClosed)
}

func TestChangesKeys(t *testing.T) {
	db := open(t, Config{IDMode: IDMapped})
	changes, err := db.Changes()
	ok(t, err)
	defer changes.Close()

	ok(t, changes.InsertKey("a", []Facet{{"x", "1"}}, nil))
	ok(t, changes.InsertKey("b", []Facet{{"x", "1"}}, nil))
	ok(t, changes.PatchKey("a", []Facet{{"x", "2"}}, []Facet{{"x", ""}}, nil))
	ok(t, changes.DeleteKey("b"))
	expectErr(t, changes.Insert(1, []Facet{{"x", "1"}}, nil), ErrWrongIDMode)
	ok(t, changes.Commit())
	ok(t, db.Update())

	r := query(t, db, Query{Limit: 10, Facets: []FacetRequest{{Name: "x", MinCount: 1}}})
	if fmt.Sprint(r.Keys) != "[a]" || fmt.Sprint(r.Panels[0].Values) != "[{2 1 false}]" {
		t.Fatalf("keys=%v panels=%v", r.Keys, r.Panels)
	}
}

func TestErrors(t *testing.T) {
	db := open(t, Config{SortFields: []string{"price"}})
	_, err := db.Query(Query{Limit: 1, Sort: "nope"})
	expectErr(t, err, ErrUnknownSortField)
	if err.Error() != "facetdb: UnknownSortField" {
		t.Fatal(err)
	}
	expectErr(t, db.Insert(1, []Facet{{"price", "abc"}}, nil), ErrInvalidSortValue)
	expectErr(t, db.Insert(1, []Facet{{"a", strings.Repeat("v", 70000)}}, nil), ErrFacetTooLong)
	if errors.Is(err, ErrFacetTooLong) {
		t.Fatal("errors with different names matched")
	}

	_, err = Open(Config{Path: filepath.Join(t.TempDir(), "db"), IDMode: 9})
	var e *Error
	if !errors.As(err, &e) || e.Name != "InvalidIdMode" {
		t.Fatalf("expected InvalidIdMode, got %v", err)
	}
}

func TestClosed(t *testing.T) {
	db := open(t, Config{})
	ok(t, db.Close())
	ok(t, db.Close())
	expectErr(t, db.Insert(1, []Facet{{"a", "b"}}, nil), ErrClosed)
	expectErr(t, db.Update(), ErrClosed)
	_, err := db.Query(Query{})
	expectErr(t, err, ErrClosed)
	_, err = db.Changes()
	expectErr(t, err, ErrClosed)
}

func TestIsolated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	_, err := Open(Config{Path: path, Isolated: []string{"a*b"}})
	expectErr(t, err, ErrInvalidIsolatedPattern)

	db := open(t, Config{Path: path, HierarchySep: '/', Isolated: []string{"fav:*"}})
	for id, facets := range map[uint32][]Facet{
		1: {{"origin", "china"}, {"fav:9001", "tea/green"}},
		2: {{"origin", "japan"}, {"fav:9001", "tea/green"}},
		3: {{"origin", "china"}},
	} {
		ok(t, db.Insert(id, facets, nil))
	}
	ok(t, db.Update())

	r := query(t, db, Query{
		Limit:   10,
		Clauses: []Clause{{Name: "fav:9001", Values: []string{"tea"}}, {Name: "origin", Values: []string{"china"}}},
	})
	if fmt.Sprint(r.Docs) != "[1]" {
		t.Fatalf("docs=%v", r.Docs)
	}

	_, err = db.Query(Query{Facets: []FacetRequest{{Name: "fav:9001"}}})
	expectErr(t, err, ErrIsolatedFacet)
}

func TestText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	_, err := Open(Config{Path: path, HierarchySep: 'a', TextFields: []string{"title"}})
	expectErr(t, err, ErrInvalidHierarchySep)
	_, err = Open(Config{Path: path, TextFields: []string{"title"}, SortFields: []string{"title"}})
	expectErr(t, err, ErrInvalidTextFields)

	db := open(t, Config{
		Path:           path,
		HierarchySep:   '/',
		SortFields:     []string{"price"},
		TextFields:     []string{"title"},
		TextCategories: []string{"category"},
	})
	expectErr(t, db.Insert(9, []Facet{{"", "x"}}, nil), ErrInvalidFacetName)
	for id, facets := range map[uint32][]Facet{
		1: {{"title", "Heineken Lager"}, {"category", "alcohol/beer"}, {"price", "2"}},
		2: {{"title", "Non-Alcoholic Beer"}, {"category", "beverages/alcohol-free"}, {"price", "3"}},
		3: {{"title", "Root Beer"}, {"category", "beverages/soda"}, {"price", "1"}},
		4: {{"title", "Chicken Noodle Soup"}, {"category", "pantry/soup"}, {"price", "4"}},
		5: {{"title", "Chicken Nuggets"}, {"category", "frozen"}, {"price", "5"}},
	} {
		ok(t, db.Insert(id, facets, nil))
	}
	ok(t, db.Update())

	for text, expected := range map[string]string{
		"alcohol":      "[1]",
		"beer":         "[1 3 2]",
		"root beer":    "[3]",
		"chiken soup":  "[4]",
		"sans alcohol": "[2]",
		"zero":         "[]",
	} {
		r := query(t, db, Query{Text: text, Limit: 10})
		if fmt.Sprint(r.Docs) != expected || r.Partial {
			t.Errorf("%q: docs=%v partial=%v, expected %s", text, r.Docs, r.Partial, expected)
		}
	}

	r := query(t, db, Query{
		Text:   "chicken",
		Sort:   "price",
		Desc:   true,
		Limit:  10,
		Facets: []FacetRequest{{Name: "category", MinCount: 1}},
	})
	if fmt.Sprint(r.Docs) != "[5 4]" || fmt.Sprint(r.Panels[0].Values) != "[{frozen 1 false} {pantry 1 true}]" {
		t.Fatalf("docs=%v panels=%v", r.Docs, r.Panels)
	}

	r = query(t, db, Query{Text: "the", Limit: 10})
	if r.Total != 5 || !r.TextIgnored || r.Partial {
		t.Fatalf("total=%d ignored=%v partial=%v", r.Total, r.TextIgnored, r.Partial)
	}
	if query(t, db, Query{Text: "beer"}).TextIgnored {
		t.Fatal("beer was ignored")
	}

	plain := open(t, Config{})
	_, err = plain.Query(Query{Text: "beer"})
	expectErr(t, err, ErrNoTextFields)

	r = query(t, db, Query{Text: "soup nuggets", Limit: 10})
	if r.Total != 2 || !r.Partial {
		t.Fatalf("total=%d partial=%v", r.Total, r.Partial)
	}
}

func TestConcurrent(t *testing.T) {
	db := open(t, Config{})
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				if g == 0 {
					if err := db.Insert(uint32(i), []Facet{{"n", fmt.Sprint(i % 7)}}, nil); err != nil {
						t.Error(err)
						return
					}
					if err := db.Update(); err != nil {
						t.Error(err)
						return
					}
					continue
				}
				if _, err := db.Query(Query{Limit: 5, Clauses: []Clause{{Name: "n", Values: []string{"1", "2"}}}, Facets: []FacetRequest{{Name: "n"}}}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkChangesInsert(b *testing.B) {
	db, err := Open(Config{Path: filepath.Join(b.TempDir(), "db"), SortFields: []string{"price"}})
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	changes, err := db.Changes()
	if err != nil {
		b.Fatal(err)
	}
	defer changes.Close()

	facets := []Facet{{"category", "tea/green"}, {"brand", "acme"}, {"origin", "china"}, {"tag", "organic"}, {"tag", "loose"}, {"price", "12.5"}}
	for i := 0; b.Loop(); i++ {
		if err := changes.Insert(uint32(i), facets, nil); err != nil {
			b.Fatal(err)
		}
		if i%1000 == 999 {
			if err := changes.Commit(); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func TestPayloads(t *testing.T) {
	db := open(t, Config{PayloadMode: PayloadJSONChecked})

	ok(t, db.Insert(1, []Facet{{"color", "red"}}, []byte(`{"id":1}`)))
	ok(t, db.Insert(2, []Facet{{"color", "red"}}, []byte(`{"id":2}`)))
	ok(t, db.Insert(3, []Facet{{"color", "blue"}}, nil))
	expectErr(t, db.Insert(4, []Facet{{"color", "red"}}, []byte(`{nope`)), ErrInvalidJSON)
	ok(t, db.Update())

	r := query(t, db, Query{Limit: 10, Payloads: true})
	if len(r.Payloads) != 3 || string(r.Payloads[0]) != `{"id":1}` || string(r.Payloads[1]) != `{"id":2}` || r.Payloads[2] != nil {
		t.Fatalf("payloads: %q", r.Payloads)
	}

	// nil keeps it, empty removes it
	ok(t, db.Patch(1, []Facet{{"color", "blue"}}, []Facet{{"color", "red"}}, nil))
	ok(t, db.Patch(2, nil, nil, []byte{}))
	ok(t, db.Patch(3, nil, nil, []byte(`[3]`)))
	ok(t, db.Update())

	r = query(t, db, Query{
		Limit:    10,
		Payloads: true,
		JSON:     true,
		Facets:   []FacetRequest{{Name: "color", MinCount: 1}},
	})
	expected := `{"total":3,"generation":2,"partial":false,"text_ignored":false,"results":[{"id":1},null,[3]],` +
		`"facets":[{"name":"color","parent":"","values":[{"value":"blue","count":2,"has_children":false},{"value":"red","count":1,"has_children":false}]}]}`
	if string(r.JSON) != expected {
		t.Fatalf("json:\n%s\n%s", r.JSON, expected)
	}

	r = query(t, db, Query{Limit: 10, JSON: true})
	if !strings.Contains(string(r.JSON), `"results":[1,2,3]`) || r.Payloads != nil {
		t.Fatalf("ids: %s", r.JSON)
	}
}

// Whatever the cache size, an update's payloads replace the ones returned
// before it.
func TestPayloadCacheSize(t *testing.T) {
	for _, size := range []int64{0, -1, 1 << 20} {
		db := open(t, Config{PayloadCacheSize: size})
		for _, want := range []string{"one", "two"} {
			ok(t, db.Insert(1, []Facet{{"color", "red"}}, []byte(want)))
			ok(t, db.Update())
			// twice: the second can come from the cache
			for range 2 {
				r := query(t, db, Query{Limit: 10, Payloads: true})
				if len(r.Payloads) != 1 || string(r.Payloads[0]) != want {
					t.Fatalf("size %d: %q, want %q", size, r.Payloads, want)
				}
			}
		}
	}
}

func TestPayloadsMapped(t *testing.T) {
	db := open(t, Config{IDMode: IDMapped})
	payload := []byte{0, 1, 2, 0xff}
	ok(t, db.InsertKey("a\"b", []Facet{{"x", "1"}}, payload))
	ok(t, db.Update())

	r := query(t, db, Query{Limit: 10, Payloads: true})
	if len(r.Payloads) != 1 || string(r.Payloads[0]) != string(payload) {
		t.Fatalf("payloads: %q", r.Payloads)
	}
	_, err := db.Query(Query{Limit: 10, Payloads: true, JSON: true})
	expectErr(t, err, ErrPayloadsNotJSON)

	r = query(t, db, Query{Limit: 10, JSON: true})
	if !strings.Contains(string(r.JSON), `"results":["a\"b"]`) {
		t.Fatalf("keys: %s", r.JSON)
	}
}
