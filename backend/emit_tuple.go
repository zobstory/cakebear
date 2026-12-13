package backend

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Tuples (S2 plan D6). A tuple of differing types is an object of a tuple
// shape (ir/tuple.go): its struct, literal, reads and copy are emit_object's.
// Its key table is a tuple's, which is what makes the runtime print and
// serialise it as the array it is, and its decoder reads an array of its
// length. A dictionary's entries are pairs made here, since only the
// program knows a pair's struct.

// tupleLayout declares the key table of tuple shape s.
func tupleLayout(s *ir.Shape) string {
	fields := make([]string, len(s.Fields))
	for i, f := range s.Positions() {
		fields[i] = strconv.Itoa(f)
	}
	return fmt.Sprintf("%s.NewTupleLayout([]int{%s})", rtPkg, strings.Join(fields, ", "))
}

// tupleDecoder is the body of tuple shape s's decoder: its own struct as it
// is, else the struct made from an array of its length, each element
// decoded into its position.
func (e *emitter) tupleDecoder(s *ir.Shape, goT string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\tif o, ok := v.(%s); ok {\n\t\treturn o\n\t}\n", goT)
	fmt.Fprintf(&b, "\tsrc := %s.DecodeTuple(v, at, %d)\n", rtPkg, len(s.Fields))
	fmt.Fprintf(&b, "\to := &%s{%s: %s}\n", shapeName(s), layoutField, e.layout(s, s.Positions()))
	for i, f := range s.Positions() {
		field := s.Fields[f]
		fmt.Fprintf(&b, "\tstep%d := at.At(%[1]d)\n\to.%s = %s(src[%[1]d], &step%[1]d)\n", i, fieldName(field.Name), e.decoderFor(field.Type))
	}
	b.WriteString("\treturn o\n")
	return b.String()
}

// pairOf emits a function making an entry of pair's type from a key k and
// a value v, and entryOf one reading the key and the value of a pair p.
func (e *emitter) pairOf(pair ir.Type, at ir.Span) string {
	head := fmt.Sprintf("func(k string, v %s) %s { return ", e.typ(pairValue(pair), at), e.typ(pair, at))
	if !pair.IsTuple() {
		return head + rtPkg + ".NewArray(k, v) }"
	}
	s := pair.Shape
	e.noteShapes(pair, at)
	return head + fmt.Sprintf("&%s{%s: %s, %s: k, %s: v} }", shapeName(s), layoutField, e.layout(s, s.Positions()),
		fieldName(s.Fields[s.At(0)].Name), fieldName(s.Fields[s.At(1)].Name))
}

func (e *emitter) entryOf(pair ir.Type, at ir.Span) string {
	head := fmt.Sprintf("func(p %s) (string, %s) { return ", e.typ(pair, at), e.typ(pairValue(pair), at))
	if !pair.IsTuple() {
		return head + "p.Get(0), p.Get(1) }"
	}
	s := pair.Shape
	e.noteShapes(pair, at)
	return head + fmt.Sprintf("p.%s, p.%s }", fieldName(s.Fields[s.At(0)].Name), fieldName(s.Fields[s.At(1)].Name))
}

// pairValue is the type of the value an entry of type pair holds, which
// Validate has checked is one.
func pairValue(pair ir.Type) ir.Type {
	if pair.IsTuple() {
		return pair.Shape.Fields[pair.Shape.At(1)].Type
	}
	return ir.String
}

// entries emits `Object.entries(d)` and `Object.fromEntries(pairs)`.
func (e *emitter) entries(x ir.Expr) (string, bool) {
	switch x := x.(type) {
	case *ir.Entries:
		e.usesRuntime = true
		return fmt.Sprintf("%s.DictEntries(%s, %s)", rtPkg, e.receiver(x.Dict, access{}), e.pairOf(*x.Typ.Elem, x.Span)), true
	case *ir.FromEntries:
		e.usesRuntime = true
		return fmt.Sprintf("%s.DictFromEntries(%s, %s)", rtPkg, e.receiver(x.Pairs, access{}), e.entryOf(*x.Pairs.ExprType().Elem, x.Span)), true
	}
	return "", false
}
