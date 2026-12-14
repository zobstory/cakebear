package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// spreadOf is the literal with a spread that initialises name in p.
func spreadOf(t *testing.T, p *ir.Program, name string) *ir.Spread {
	t.Helper()
	_, inits := declared(p)
	s, ok := inits[name].(*ir.Spread)
	if !ok {
		t.Fatalf("%s is initialised by a %T, want a literal with a spread", name, inits[name])
	}
	return s
}

// TestSpreadIsBuiltInSteps: a literal with a spread of a value is its
// entries in the order written (S2 plan D10): a property a set of its
// field, a spread its source held and a copy for each property the source's
// type has, into the literal's field of that name.
func TestSpreadIsBuiltInSteps(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type P = { x: number; y: number };
type P3 = { x: number; y: number; z?: number };
type Opt = { x?: number; y?: number };
const p: P = { x: 1, y: 2 };
function opt(): Opt | undefined { return undefined; }
const o: Opt = {};
const q: P3 = { z: 0, ...p, y: 5 };
const r: P = { ...p, ...o };
const s: P3 = { ...p, ...opt() };
const own = { ...p, w: "w" };
const paren: P3 = { z: 1, ...(p), ...(o.x === 1 ? p : undefined), ...(p)! };
`)
	// A spread's value fills no slot: it isn't fitted to the literal's type.
	if paren := spreadOf(t, p, "paren"); len(paren.Steps) != 4 {
		t.Errorf("paren has %d steps, want a property and three spreads", len(paren.Steps))
	}
	q := spreadOf(t, p, "q")
	if len(q.Steps) != 3 || q.Steps[0].Source != nil || q.Steps[1].Source == nil || q.Steps[2].Source != nil {
		t.Fatalf("q has steps %+v, want a property, a spread and a property", q.Steps)
	}
	shape := q.Typ.Shape
	if z, y := q.Steps[0], q.Steps[2]; shape.Fields[z.Field].Name != "z" || shape.Fields[y.Field].Name != "y" || z.Value.ExprType().Kind != ir.KindMaybe {
		t.Errorf("q's properties set %s and %s, want z, wrapped, then y", shape.Fields[z.Field].Name, shape.Fields[y.Field].Name)
	}
	spread := q.Steps[1]
	if !strings.Contains(spread.Name, " ") || len(spread.Copies) != 2 {
		t.Fatalf("q's spread is held as %q and copies %d properties, want a name of lowering's own and 2", spread.Name, len(spread.Copies))
	}
	for i, c := range spread.Copies {
		get, ok := c.Value.(*ir.FieldGet)
		if !ok || c.From != i || get.Field != i || shape.Fields[c.To].Name != spread.Object.ExprType().Shape.Fields[i].Name {
			t.Errorf("copy %d is %+v, want the source's property %d into the field of its name", i, c, i)
		}
		if id, ok := get.Object.(*ir.Ident); !ok || id.Name != spread.Name || id == spread.Object {
			t.Errorf("copy %d reads %v, want a read of its own of the held source", i, get.Object)
		}
	}
	// An optional property into a required one is read as its value.
	r := spreadOf(t, p, "r")
	if x := r.Steps[1].Copies[0]; r.Typ.Shape.Fields[x.To].Name != "x" {
		t.Errorf("r's second spread copies into %s first, want x", r.Typ.Shape.Fields[x.To].Name)
	} else if _, ok := x.Value.(*ir.Unwrap); !ok {
		t.Errorf("an optional x is copied into a required one as a %T, want it read as its value", x.Value)
	}
	// A source that may be undefined is held as the maybe it is.
	s := spreadOf(t, p, "s")
	if step := s.Steps[1]; step.Source.ExprType().Kind != ir.KindMaybe || step.Object.ExprType().Kind != ir.KindObject {
		t.Errorf("a spread of a %s is read as a %s, want a maybe read as its object", step.Source.ExprType(), step.Object.ExprType())
	}
	if own := spreadOf(t, p, "own"); len(own.Typ.Shape.Fields) != 3 {
		t.Errorf("an unannotated literal with a spread is a %s, want x, y and w", own.Typ)
	}
}

// TestSpreadIntoADictionary: a dictionary's literal takes a spread of a
// dictionary of its type, whole, and of an object, a key for each property.
func TestSpreadIntoADictionary(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const d: Record<string, number> = { a: 1 };
const p = { x: 1, y: 2 };
const c = true;
const e: Record<string, number> = { z: 0, ...d, ...p, ...(c && { k: 1 }), ...(c ? { t: 1 } : { f: 2, g: 3 }) };
const own = { ...d };
`)
	e := spreadOf(t, p, "e")
	if e.Typ.Kind != ir.KindDict || len(e.Steps) != 5 {
		t.Fatalf("e is a %s of %d steps, want a dictionary of 5", e.Typ, len(e.Steps))
	}
	if z := e.Steps[0]; z.Key == nil || z.Value == nil {
		t.Errorf("a dictionary's property has key %v and value %v", z.Key, z.Value)
	}
	if whole := e.Steps[1]; whole.Object.ExprType().Kind != ir.KindDict || len(whole.Copies) != 0 {
		t.Errorf("a dictionary is spread as a %s with %d copies, want it whole", whole.Object.ExprType(), len(whole.Copies))
	}
	if object := e.Steps[2]; len(object.Copies) != 2 {
		t.Errorf("an object is spread into a dictionary with %d copies, want 2", len(object.Copies))
	}
	if and, cond := e.Steps[3], e.Steps[4]; and.Test == nil || len(and.Then) != 1 || len(and.Else) != 0 || len(cond.Then) != 1 || len(cond.Else) != 2 {
		t.Errorf("conditional spreads have %d/%d and %d/%d properties, want 1/0 and 1/2", len(and.Then), len(and.Else), len(cond.Then), len(cond.Else))
	}
	if own := spreadOf(t, p, "own"); own.Typ.Kind != ir.KindDict {
		t.Errorf("an unannotated spread of a dictionary is a %s, want a dictionary", own.Typ)
	}
}

// TestConditionalSpreadAlone: a literal whose only spreads are conditional
// ones of literals is still a literal for each way they can go (M5 plan
// D7), not built in steps; beside a spread of a value it is a step.
func TestConditionalSpreadAlone(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, spreadSrc+"const o: Opts = { a: 1 };\nconst alone: Opts = { a: 1, ...(c && { label: \"x\" }) };\nconst mixed: Opts = { ...o, ...(c && { label: \"x\" }) };\n")
	_, inits := declared(p)
	if _, ok := inits["alone"].(*ir.Cond); !ok {
		t.Errorf("a conditional spread alone lowers to a %T, want a Cond between literals", inits["alone"])
	}
	if mixed := spreadOf(t, p, "mixed"); len(mixed.Steps) != 2 || mixed.Steps[1].Test == nil {
		t.Errorf("a conditional spread beside a value's has steps %+v", mixed.Steps)
	}
}

// TestSpreadValueRefusals: what a spread still refuses, each by name.
func TestSpreadValueRefusals(t *testing.T) {
	t.Parallel()
	const head = `type P = { x: number; y: number };
type P3 = { x: number; y: number; z: number };
type U = { kind: "a"; x: number } | { kind: "b"; y: number };
const p: P = { x: 1, y: 2 };
const p3: P3 = { x: 1, y: 2, z: 3 };
const d: Record<string, number> = {};
function u(): U { return { kind: "a", x: 1 }; }
`
	for _, tt := range []struct{ name, src, want string }{
		{"a property the type lacks", "const q: P = { ...p3 };\n",
			"a spread of a P3 into a P is not supported: it has a property the literal's type lacks, z, and an object has exactly the properties of its type in cakebear, so list the properties to copy"},
		{"a union", "const q = { ...u() };\n", "a literal spreading a union's value is not supported yet: narrow it to one member first"},
		{"a union into a member", "const q: { kind: string; x?: number; y?: number } = { ...u() };\n", "narrow it to one member first"},
		{"an array", "const xs = [1];\nconst q = { ...xs };\n", "not supported yet"},
		{"a dictionary into an object", "const q: { x?: number } = { ...d };\n", "a dictionary spreads into one of the same type"},
		{"a dictionary of another type", "const q: Record<string, number | undefined> = { ...d };\n", "a dictionary spreads into one of the same type"},
		{"a property of another type", "const q: Record<string, string> = { ...({ a: \"a\" }), ...(p as unknown as { x: string; n: { v: number } }) };\n",
			"its property n, a { v: number }, can't be a string"},
		{"an unknown", "const j: unknown = JSON.parse(\"{}\");\nconst q = { ...(j as object) };\n", "not supported"},
		{"c && v", "const c = p.x > 0;\nconst q: { x?: number; y?: number } = { ...(c && p) };\n",
			"a spread of `c && v` is not supported yet, but for a literal v: write ...(c ? v : undefined), which spreads nothing where c doesn't hold"},
		{"a spread in a conditional spread", "const c = p.x > 0;\nconst q: P = { ...p, ...(c && { ...p }) };\n", "a spread inside a spread literal is not supported yet"},
		{"a required property a test may leave out", "const o: { x?: number } = {};\nconst q: P = { ...o, ...(true && { x: 1, y: 2 }) };\n",
			"a literal whose spreads may leave out x, a required property of P, is not supported yet: write x in the literal itself"},
		{"readonly into mutable", "type RO = { readonly inner: { readonly v: number } };\nconst ro: RO = { inner: { v: 1 } };\nconst q: { inner: { v: number } } = { ...ro };\n",
			"cakebear refuses a readonly value where a mutable one is wanted"},
		{"a shared object in a handler", raceImport + "const shared: { inner: { v: number } } = { inner: { v: 1 } };\ncreateServer((req, res) => {\n  const c = { ...shared };\n  res.end(String(c.inner.v));\n});\n",
			"can't use `shared`, an object created outside it"},
	} {
		_, errs := lowerProgram(t, head+tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
