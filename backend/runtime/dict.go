package runtime

import (
	"slices"
	"strconv"
	"sync/atomic"
)

// Dictionaries (S2 plan D2): the value of a `Record<string, V>` or an index
// signature, an object whose keys the program chooses as it runs.
//
// Its keys list as V8 lists an object's (s2-node R1, R2): integer-like keys
// first, ascending, then every other key in the order it was added. A key
// deleted and added again goes last, unless it is integer-like, and an
// overwrite keeps its place.
//   - Integer-like keys live in a Go map, and their sorted list is rebuilt
//     when a listing finds it stale: a write costs what a map's does.
//   - Every other key lives in one slice, in insertion order. Up to
//     dictSmall of them are found by scanning, and past that through a map.
//     A delete leaves a tombstone, dropped once they outnumber what is left.
//
// A dictionary is a reference, as an object is, so `===` is pointer equality.
// It is an Object too: printing and JSON.stringify take it through a key
// table it makes of its keys when asked (Layout).
//
// What a listing makes, the sorted index keys and the key table, is kept
// behind atomic pointers and never changed once stored: a frozen const
// dictionary is read by every request at once (M4 plan D10b), and a read
// that lists it must not be a write the others can see half of.
//
// What a dictionary inherits (R5, R28) follows an unknown's object
// (unknown_object.go): `in` is true for Object.prototype's names, and a read
// of one the dictionary doesn't have itself fails, since what Node gives is
// a function no V holds. An assignment to `__proto__` does nothing, as in
// Node (R6), where a literal's computed key of that name is an own key (R7).

// Dict is a dictionary of V.
type Dict[V any] struct {
	idx    map[uint32]V
	sorted atomic.Pointer[[]uint32] // idx's keys, ascending; nil when stale

	pos  map[string]int32 // a string key's slot in ents, past dictSmall keys
	ents []dictEntry[V]
	dead int // tombstones in ents

	// listed is the dictionary as a listing sees it, made by Layout and
	// dropped by any write that adds or removes a key.
	listed atomic.Pointer[dictListing]
}

type dictEntry[V any] struct {
	key  string
	val  V
	live bool
}

// dictListing is a dictionary's keys in V8's order, as a key table, and
// where each one's value is: an index key (ents < 0) or a slot in ents.
type dictListing struct {
	layout *Layout
	index  []uint32
	slots  []int32
}

// dictSmall is how many string keys a dictionary holds before it finds them
// through a map.
const dictSmall = 8

// NewDict is an empty dictionary with room for n string keys.
func NewDict[V any](n int) *Dict[V] {
	d := &Dict[V]{}
	if n > 0 {
		d.ents = make([]dictEntry[V], 0, n)
	}
	return d
}

// With is a literal's entry, `{ [key]: v }`, returning the dictionary for
// the next: Set, but that `__proto__` is a key like any other here (R7).
func (d *Dict[V]) With(key string, v V) *Dict[V] {
	d.set(key, v)
	return d
}

// Spread is a literal's `...src`: each of src's keys and its value, in V8's
// order, as With sets one, so a key d has keeps its place and takes src's
// value (R13). It returns d, as With does.
func (d *Dict[V]) Spread(src *Dict[V]) *Dict[V] {
	src.Each(d.set)
	return d
}

func (d *Dict[V]) find(key string) (int32, bool) {
	if d.pos != nil {
		i, ok := d.pos[key]
		return i, ok
	}
	for i := range d.ents {
		if e := &d.ents[i]; e.live && e.key == key {
			return int32(i), true
		}
	}
	return 0, false
}

// own is the value of key, and whether the dictionary has it itself.
func (d *Dict[V]) own(key string) (V, bool) {
	if n, ok := jsonArrayIndex(key); ok {
		v, ok := d.idx[n]
		return v, ok
	}
	if i, ok := d.find(key); ok {
		return d.ents[i].val, true
	}
	var zero V
	return zero, false
}

// Lookup is `d[key]`: the value, and whether there is one. A key the
// dictionary doesn't have reads undefined (R3), but for a name every object
// inherits, which fails: Node gives Object.prototype's function.
func (d *Dict[V]) Lookup(key string) (V, bool) {
	v, ok := d.own(key)
	if !ok && inheritedName(key) {
		panic("cakebear: " + key + " is what every object inherits from Object.prototype, which a dictionary's value can't hold; a dictionary read by a key that may be one needs Object.hasOwn first")
	}
	return v, ok
}

// inheritedName reports whether key is one of Object.prototype's names,
// which are 7 to 20 bytes long.
func inheritedName(key string) bool {
	return len(key) >= 7 && len(key) <= 20 && objectPrototype[key]
}

// Has is `Object.hasOwn(d, key)`: whether key is one of the dictionary's.
func (d *Dict[V]) Has(key string) bool {
	_, ok := d.own(key)
	return ok
}

// In is `key in d`: the dictionary's own keys, and what every object
// inherits (R28).
func (d *Dict[V]) In(key string) bool {
	return d.Has(key) || inheritedName(key)
}

// Set is `d[key] = v`. For `__proto__` it does nothing, as Node's does for
// any value that isn't an object or null (R6).
func (d *Dict[V]) Set(key string, v V) {
	if key != "__proto__" {
		d.set(key, v)
	}
}

func (d *Dict[V]) set(key string, v V) {
	if n, ok := jsonArrayIndex(key); ok {
		if d.idx == nil {
			d.idx = make(map[uint32]V)
		}
		if _, had := d.idx[n]; !had {
			d.sorted.Store(nil)
			d.listed.Store(nil)
		}
		d.idx[n] = v
		return
	}
	if i, ok := d.find(key); ok {
		d.ents[i].val = v // an overwrite keeps its place
		return
	}
	if d.pos == nil && len(d.ents) >= dictSmall {
		d.pos = make(map[string]int32, 2*dictSmall)
		for i := range d.ents {
			if d.ents[i].live {
				d.pos[d.ents[i].key] = int32(i)
			}
		}
	}
	if d.pos != nil {
		d.pos[key] = int32(len(d.ents))
	}
	d.ents = append(d.ents, dictEntry[V]{key, v, true})
	d.listed.Store(nil)
}

// Delete is `delete d[key]`, which is true whether or not the key was there
// (R2).
func (d *Dict[V]) Delete(key string) bool {
	if n, ok := jsonArrayIndex(key); ok {
		if _, had := d.idx[n]; had {
			delete(d.idx, n)
			d.sorted.Store(nil)
			d.listed.Store(nil)
		}
		return true
	}
	i, ok := d.find(key)
	if !ok {
		return true
	}
	if d.pos != nil {
		delete(d.pos, key)
	}
	d.ents[i] = dictEntry[V]{}
	d.dead++
	d.listed.Store(nil)
	if d.dead > dictSmall && d.dead > len(d.ents)/2 {
		d.compact()
	}
	return true
}

// compact drops the tombstones, keeping the order of what is left.
func (d *Dict[V]) compact() {
	j := 0
	for i := range d.ents {
		if !d.ents[i].live {
			continue
		}
		d.ents[j] = d.ents[i]
		if d.pos != nil {
			d.pos[d.ents[j].key] = int32(j)
		}
		j++
	}
	clear(d.ents[j:])
	d.ents, d.dead = d.ents[:j], 0
}

// Len is how many keys the dictionary has.
func (d *Dict[V]) Len() int { return len(d.idx) + len(d.ents) - d.dead }

// indexKeys is the integer-like keys, ascending: made when a listing finds
// none stored, and not changed after.
func (d *Dict[V]) indexKeys() []uint32 {
	if len(d.idx) == 0 {
		return nil
	}
	if keys := d.sorted.Load(); keys != nil {
		return *keys
	}
	keys := make([]uint32, 0, len(d.idx))
	for n := range d.idx {
		keys = append(keys, n)
	}
	slices.Sort(keys)
	d.sorted.Store(&keys)
	return keys
}

// Each calls f with every key and its value, in V8's order. f must not add
// or remove a key. A compaction moves entries only on a delete, so a slot a
// listing holds is good until the next write, which drops the listing.
func (d *Dict[V]) Each(f func(key string, v V)) {
	for _, n := range d.indexKeys() {
		f(strconv.FormatUint(uint64(n), 10), d.idx[n])
	}
	for i := range d.ents {
		if e := &d.ents[i]; e.live {
			f(e.key, e.val)
		}
	}
}

// Keys is `Object.keys(d)`: a new array, in V8's order.
func (d *Dict[V]) Keys() *Array[string] {
	keys := make([]string, 0, d.Len())
	d.Each(func(key string, _ V) { keys = append(keys, key) })
	return &Array[string]{items: keys}
}

// listing is the dictionary as a listing sees it, made once for each set of
// keys.
func (d *Dict[V]) listing() *dictListing {
	if l := d.listed.Load(); l != nil {
		return l
	}
	n := d.Len()
	l := &dictListing{index: d.indexKeys()}
	l.slots = make([]int32, 0, n-len(l.index))
	keys, fields := make([]string, 0, n), make([]int, n)
	for i := range fields {
		fields[i] = i
	}
	for _, k := range l.index {
		keys = append(keys, strconv.FormatUint(uint64(k), 10))
	}
	for i := range d.ents {
		if d.ents[i].live {
			keys = append(keys, d.ents[i].key)
			l.slots = append(l.slots, int32(i))
		}
	}
	l.layout = NewLayout(keys, fields)
	d.listed.Store(l)
	return l
}

// Layout is the dictionary's keys as a key table, in V8's order: what makes
// it an Object, for printing and JSON.stringify.
func (d *Dict[V]) Layout() *Layout { return d.listing().layout }

// Field is the value of the i-th key Layout lists.
func (d *Dict[V]) Field(i int) any {
	l := d.listing()
	if i < len(l.index) {
		return d.idx[l.index[i]]
	}
	return d.ents[l.slots[i-len(l.index)]].val
}

// CloneObject copies the dictionary for a Cloner, its values through it.
func (d *Dict[V]) CloneObject(c *Cloner) Object {
	cp := &Dict[V]{}
	c.Remember(d, cp)
	if len(d.idx) > 0 {
		cp.idx = make(map[uint32]V, len(d.idx))
		for n, v := range d.idx {
			cp.idx[n] = CloneValue(c, v)
		}
	}
	for i := range d.ents {
		if e := &d.ents[i]; e.live {
			cp.set(e.key, CloneValue(c, e.val))
		}
	}
	return cp
}
