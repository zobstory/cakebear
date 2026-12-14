package lower

import (
	"strings"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Mixed unions (S2 plan, step 6b): a union whose members are of different
// kinds, `string | number`, `string | Author`, `string | string[]`. It is
// held as an unknown is (ir.Mixed), so everything an unknown does, it does:
// a member is boxed into its slot, a read the checker has narrowed is
// unboxed to what it narrowed it to, and `typeof`, `Array.isArray`,
// truthiness, `===`, String(), a template, console.log and JSON.stringify
// take it as they take an unknown. Lowering has no narrowing rule of its
// own: it takes the checker's word, as it does for a union of objects.

// mixedOf is the mixed union of members, the types of a union's members
// that are neither null nor undefined, or ir.Invalid, saying why, where one
// of them is no data an unknown holds.
func (l *lowerer) mixedOf(members []ir.Type, undefined, null bool) ir.Type {
	for _, m := range members {
		if why := mixedMember(m); why != "" {
			l.because("a union with " + aType(m) + " among members of other kinds is not supported yet: " + why)
			return ir.Invalid
		}
	}
	return ir.MixedOf(l.p.shapes.InternMixed(members, undefined, null))
}

// mixedMember says why m can't be a member of a mixed union, or "".
func mixedMember(m ir.Type) string {
	switch {
	case m == ir.Number, m == ir.String, m == ir.Boolean:
		return ""
	case m.IsExtension():
		return "its values are held as a number or a string, which the union would then hold too"
	case m.Kind == ir.KindFunc:
		return "a function is called by what it is, and printed as nothing cakebear has"
	case m.Kind == ir.KindUnknown:
		return "it is every value already"
	case m.IsTuple() || holdsTuple(m, nil):
		return "it holds a tuple of differing types"
	case m.Kind == ir.KindObject, m.Kind == ir.KindArray, m.Kind == ir.KindDict:
		if what := ir.Unserializable(m, nil); what != "" {
			return "it holds " + what
		}
		return ""
	}
	return "only strings, numbers, booleans, the program's own objects, arrays and dictionaries are"
}

// mixedLike reports whether t, a union, has a primitive among its members
// besides null and undefined: what a mixed union that refers to itself has,
// and a union of objects that does hasn't.
func mixedLike(t *checker.Type) bool {
	for _, m := range t.Types() {
		if m.Flags()&(checker.TypeFlagsStringLike|checker.TypeFlagsNumberLike|checker.TypeFlagsBooleanLike) != 0 {
			return true
		}
	}
	return false
}

// mixedAgain is the type of t, a mixed union being mapped, met again
// inside itself. Through an object's property, as `author: string | Author`
// is where an Author's posts hold their author, it is reserved, for the
// property to be of (ir.Shapes.ReserveMixed). Straight through an array or
// a dictionary, `type J = string | J[]`, it is refused: a value of it has
// no depth a type says.
func (l *lowerer) mixedAgain(t *checker.Type) ir.Type {
	if len(l.p.pending)-l.p.dicts <= l.p.unionDepth[t] {
		l.because("a union that holds itself in an array or a dictionary, " + l.checker.TypeToString(t) + ", is not supported yet")
		return ir.Invalid
	}
	if l.p.mixed[t] == nil {
		if l.p.mixed == nil {
			l.p.mixed = map[*checker.Type]*ir.Mixed{}
		}
		l.p.mixed[t] = l.p.shapes.ReserveMixed(l.checker.TypeToString(t))
	}
	return ir.MixedOf(l.p.mixed[t])
}

// mixedDefined is the type of t, a mixed union that held itself and was
// reserved, now that it has been mapped to typ: the reserved union, given
// typ's members. Where typ is no mixed union, what was classified meanwhile
// may hold the reserved one, which never gets members: it is forgotten, as
// unionDefined forgets it.
func (l *lowerer) mixedDefined(reserved *ir.Mixed, typ ir.Type, logged int) ir.Type {
	if typ.Kind == ir.KindUnknown && typ.Mixed != nil {
		l.p.shapes.AdoptMixed(reserved, typ.Mixed)
		return ir.MixedOf(reserved)
	}
	for _, o := range l.p.objectLog[logged:] {
		delete(l.p.objects, o)
	}
	l.p.objectLog = l.p.objectLog[:logged]
	return ir.Invalid
}

// mixedMemberFor picks the member of slot, a mixed union the checker types
// ct, that the literal n is: the one object or dictionary an object literal
// can be assigned to, or the one array an array literal can. The literal's
// own type is not asked, since it leaves out what a member makes optional.
func (l *lowerer) mixedMemberFor(n *ast.Node, ct *checker.Type, slot ir.Type) ir.Type {
	array := n.Kind == ast.KindArrayLiteralExpression
	own := l.checker.GetTypeAtLocation(n)
	found := ir.Invalid
	for _, m := range objectMembers(l.checker.GetNonNullableType(ct)) { // union.go
		if !l.checker.IsTypeAssignableTo(own, m) {
			continue
		}
		mt := l.typeFromTypeQuiet(m)
		switch {
		case !slot.Mixed.Has(mt), array != (mt.Kind == ir.KindArray):
		case found == ir.Invalid:
			found = mt
		case !found.Equal(mt):
			l.failf(n, "this literal could be more than one member of %s (%s, %s), which is not supported yet: give it a type of its own", slot, found, mt)
			return ir.Invalid
		}
	}
	if found == ir.Invalid {
		l.failf(n, "this literal is no one member of %s that cakebear can tell, which is not supported yet", slot)
	}
	return found
}

// mixedMemberOf refuses n, `x.length` or `x.toString`, where x is a mixed
// union not narrowed to one member: TypeScript allows a member every
// member of the union has, and cakebear reads one from a value it knows
// the type of. It reports whether it refused.
func (l *lowerer) mixedMemberOf(n *ast.Node) bool {
	if n.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	access := n.AsPropertyAccessExpression()
	t := l.typeFromTypeQuiet(l.checker.GetTypeAtLocation(access.Expression))
	if t.Mixed == nil {
		return false
	}
	l.failf(n, "%s of a value that may be %s is not supported yet: narrow it to one of them first, with typeof or Array.isArray",
		access.Name().Text(), orTypes(t.Mixed))
	return true
}

// orTypes spells m's members for a message: `a string or a string[]`.
func orTypes(m *ir.Mixed) string {
	var out strings.Builder
	for i, t := range m.Members {
		switch {
		case i > 0 && i == len(m.Members)-1 && !m.Null && !m.Undefined:
			out.WriteString(" or ")
		case i > 0:
			out.WriteString(", ")
		}
		out.WriteString(aType(t))
	}
	switch {
	case m.Null && m.Undefined:
		out.WriteString(", null or undefined")
	case m.Null:
		out.WriteString(" or null")
	case m.Undefined:
		out.WriteString(" or undefined")
	}
	return out.String()
}

// libraryMixed reports whether n is an argument to a function the program
// doesn't declare, whose declaration types that parameter as a union, as
// setHeader's value is `number | string | readonly string[]`. Lowering
// gives such a call the types it needs, so the slot is none the IR holds
// and nothing is boxed into it, as for a library's unknown (libraryTyped).
func (l *lowerer) libraryMixed(n *ast.Node) bool {
	t := l.libraryParam(n)
	return t != nil && t.Flags()&checker.TypeFlagsUnion != 0
}
