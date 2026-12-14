package backend

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Mixed unions (S2 plan, step 6b). A mixed union's value is an unknown's,
// a Go `any`, so a member is boxed in and unboxed out as an unknown's is
// (emit_errors.go), and nothing else of it is emitted but its decoder.

// mixedDecoder is the body of m's decoder, a checked cast into it. The
// value decides the member: a primitive m holds is the value as it is, an
// array is decoded as m's array, an object as its object or dictionary,
// and anything else is the cast's TypeError.
func (e *emitter) mixedDecoder(m *ir.Mixed) string {
	var prims []string
	arr, obj := "nil", "nil"
	for _, t := range m.Members {
		switch t.Kind {
		case ir.KindNumber:
			prims = append(prims, "float64")
		case ir.KindString:
			prims = append(prims, "string")
		case ir.KindBoolean:
			prims = append(prims, "bool")
		case ir.KindArray:
			arr = e.memberDecoder(t)
		default:
			obj = e.memberDecoder(t)
		}
	}
	body := ""
	if len(prims) > 0 {
		body = "\tswitch v.(type) {\n\tcase " + strings.Join(prims, ", ") + ":\n\t\treturn v\n\t}\n"
	}
	return body + fmt.Sprintf("\treturn %s.DecodeMixed(v, at, %t, %t, %s, %s, %s)\n",
		rtPkg, m.Undefined, m.Null, arr, obj, strconv.Quote(mixedWant(m)))
}

// memberDecoder is t's decoder, giving its value as a mixed union holds it.
func (e *emitter) memberDecoder(t ir.Type) string {
	return fmt.Sprintf("func(v any, at *%s.DecodePath) any { return %s(v, at) }", rtPkg, e.decoderFor(t))
}

// mixedWant is what m wants, in a mismatch's message: `a string, a number
// or null`.
func mixedWant(m *ir.Mixed) string {
	var want []string
	for _, t := range m.Members {
		if w := wantOf(t); !slices.Contains(want, w) {
			want = append(want, w)
		}
	}
	if m.Null {
		want = append(want, "null")
	}
	if m.Undefined {
		want = append(want, "undefined")
	}
	return orList(want) // emit_union.go
}
