package runtime

import (
	"bufio"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestDictGoldens holds a dictionary to what Node 24.18 made of 400 scripts
// run on a plain object (testdata/gen-dict-goldens.mjs): every read, every
// `in`, every listing of its entries in V8's order, and at the end how it
// prints and serialises.
func TestDictGoldens(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/dict-goldens.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	lines, checks := 0, 0
	for sc.Scan() {
		lines++
		var g struct {
			Ops     [][]json.RawMessage `json:"ops"`
			Inspect string              `json:"inspect"`
			JSON    string              `json:"json"`
			In      json.RawMessage     `json:"in"`
		}
		if err := json.Unmarshal(sc.Bytes(), &g); err != nil {
			t.Fatalf("line %d: %v", lines, err)
		}
		if g.In != nil {
			lines--
			dictInherited(t, sc.Bytes())
			continue
		}
		d := NewDict[float64](0)
		for i, op := range g.Ops {
			var kind, key string
			arg := func(n int, into any) {
				if err := json.Unmarshal(op[n], into); err != nil {
					t.Fatalf("line %d op %d: %v", lines, i, err)
				}
			}
			arg(0, &kind)
			if kind != "l" {
				arg(1, &key)
			}
			checks++
			switch kind {
			case "s":
				var v float64
				arg(2, &v)
				d.Set(key, v)
			case "d":
				if !d.Delete(key) {
					t.Fatalf("line %d op %d: delete %q was false", lines, i, key)
				}
			case "g":
				var want *float64
				arg(2, &want)
				got, ok := d.Lookup(key)
				if ok != (want != nil) || (ok && got != *want) {
					t.Fatalf("line %d op %d: d[%q] = %v, %v; want %s", lines, i, key, got, ok, op[2])
				}
			case "h":
				var want bool
				arg(2, &want)
				if d.Has(key) != want {
					t.Fatalf("line %d op %d: %q in d = %v, want %v", lines, i, key, !want, want)
				}
			case "l":
				var want [][2]json.RawMessage
				arg(1, &want)
				if got := dictListed(d); got != string(op[1]) {
					t.Fatalf("line %d op %d: entries\n got %s\nwant %s", lines, i, got, op[1])
				}
				if d.Len() != len(want) || d.Keys().Len() != len(want) {
					t.Fatalf("line %d op %d: Len %d, Keys %d, want %d", lines, i, d.Len(), d.Keys().Len(), len(want))
				}
			default:
				t.Fatalf("line %d op %d: unknown op %q", lines, i, kind)
			}
		}
		if got := Inspect(d); got != g.Inspect {
			t.Fatalf("line %d: inspect\n got %s\nwant %s", lines, got, g.Inspect)
		}
		if got := JSONStringify(d, JSONGap{}, nil); got != g.JSON {
			t.Fatalf("line %d: JSON.stringify\n got %s\nwant %s", lines, got, g.JSON)
		}
		// A copy lists as its original does, and is its own dictionary.
		cp := CloneValue(&Cloner{}, d)
		if cp == d || dictListed(cp) != dictListed(d) {
			t.Fatalf("line %d: the copy lists %s, the original %s", lines, dictListed(cp), dictListed(d))
		}
		cp.Set("only in the copy", 1)
		if d.Has("only in the copy") {
			t.Fatalf("line %d: a write to the copy reached the original", lines)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if lines != 400 {
		t.Fatalf("read %d scripts, want 400", lines)
	}
	t.Logf("%d scripts, %d operations", lines, checks)
}

// dictListed is the dictionary's entries as JSON.stringify writes
// Object.entries of it, read through Each.
func dictListed(d *Dict[float64]) string {
	var b strings.Builder
	b.WriteByte('[')
	d.Each(func(key string, v float64) {
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(key)
		n, _ := json.Marshal(v)
		b.WriteString("[" + string(k) + "," + string(n) + "]")
	})
	b.WriteByte(']')
	return b.String()
}

// TestDictListingFollowsWrites holds the key table a listing makes to the
// dictionary's keys after each kind of write: one made before a write must
// not be what a later listing reads.
func TestDictListingFollowsWrites(t *testing.T) {
	t.Parallel()
	d := NewDict[float64](2).With("b", 1).With("a", 2)
	steps := []struct {
		do   func()
		want string
	}{
		{func() {}, "{ b: 1, a: 2 }"},
		{func() { d.Set("b", 3) }, "{ b: 3, a: 2 }"},
		{func() { d.Set("7", 4) }, "{ '7': 4, b: 3, a: 2 }"},
		{func() { d.Set("7", 5) }, "{ '7': 5, b: 3, a: 2 }"},
		{func() { d.Delete("b") }, "{ '7': 5, a: 2 }"},
		{func() { d.Set("b", 6) }, "{ '7': 5, a: 2, b: 6 }"},
		{func() { d.Delete("7") }, "{ a: 2, b: 6 }"},
		{func() { d.Delete("a"); d.Delete("b") }, "{}"},
	}
	for i, s := range steps {
		s.do()
		if got := Inspect(d); got != s.want {
			t.Fatalf("step %d: got %s, want %s", i, got, s.want)
		}
	}
}

// dictInherited holds a dictionary to the goldens' last line: what every
// object inherits, and what `__proto__` does assigned and in a literal.
func dictInherited(t *testing.T, line []byte) {
	var g struct {
		In           [][2]any `json:"in"`
		Assigned     string   `json:"assigned"`
		Computed     string   `json:"computed"`
		ComputedJSON string   `json:"computedJSON"`
	}
	if err := json.Unmarshal(line, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.In) < 21 {
		t.Fatalf("the goldens' inherited names are %v", g.In)
	}
	inherited := 0
	for _, pair := range g.In {
		name, want := pair[0].(string), pair[1].(bool)
		if want {
			inherited++
		}
		d := NewDict[float64](0)
		if d.In(name) != want || d.Has(name) {
			t.Errorf("%q in {} = %v, want %v; own %v", name, d.In(name), want, d.Has(name))
		}
		read := func() (v float64, ok, failed bool) {
			defer func() { failed = recover() != nil }()
			v, ok = d.Lookup(name)
			return v, ok, false
		}
		if _, ok, failed := read(); failed != want || ok {
			t.Errorf("a read of %q: failed %v, want %v; found %v", name, failed, want, ok)
		}
		// Its own key of that name is a key like any other.
		d.With(name, 7)
		if v, ok, failed := read(); v != 7 || !ok || failed || !d.In(name) {
			t.Errorf("an own %q reads %v, %v; failed %v", name, v, ok, failed)
		}
	}
	if inherited != 12 {
		t.Errorf("the goldens name %d inherited names, want 12", inherited)
	}
	assigned := NewDict[float64](0)
	assigned.Set("__proto__", 1)
	assigned.Set("a", 2)
	if got := Inspect(assigned); got != g.Assigned {
		t.Errorf("after d[\"__proto__\"] = 1: got %s, want %s", got, g.Assigned)
	}
	computed := NewDict[float64](2).With("__proto__", 1).With("a", 2)
	if got := Inspect(computed); got != g.Computed {
		t.Errorf("{ [\"__proto__\"]: 1, a: 2 }: got %s, want %s", got, g.Computed)
	}
	if got := JSONStringify(computed, JSONGap{}, nil); got != g.ComputedJSON {
		t.Errorf("its JSON: got %s, want %s", got, g.ComputedJSON)
	}
}

// TestDictSharedListing lists one dictionary from many goroutines at once,
// as requests list a frozen const: under the race detector, a listing that
// wrote what another reads fails here.
func TestDictSharedListing(t *testing.T) {
	t.Parallel()
	d := NewDict[float64](0)
	for i := range 40 {
		d.Set("k"+strconv.Itoa(i), float64(i))
		d.Set(strconv.Itoa(40-i), float64(i))
	}
	want := dictListed(d)
	fresh := CloneValue(&Cloner{}, d) // nothing listed yet
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if got := dictListed(fresh); got != want {
					t.Errorf("a shared listing gave %s", got)
					return
				}
				if Inspect(fresh) == "" || fresh.Keys().Len() != 80 {
					t.Error("a shared listing lost keys")
					return
				}
			}
		}()
	}
	wg.Wait()
}
