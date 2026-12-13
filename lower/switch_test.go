package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// count is how many nodes of p's entry module match.
func count(p *ir.Program, match func(node any) bool) int {
	n := 0
	ir.Inspect(p.EntryModule(), func(node any) {
		if match(node) {
			n++
		}
	})
	return n
}

// TestSwitchLowersToIfs: the IR has no switch (S2 plan D6). One whose
// clauses each end by leaving is a chain of ifs with no loop and no flag;
// one that falls through holds the clause it entered in a number; and a
// break inside a clause's own statement runs the whole once in a loop.
func TestSwitchLowersToIfs(t *testing.T) {
	t.Parallel()
	isFor := func(node any) bool { _, ok := node.(*ir.For); return ok }
	isIf := func(node any) bool { _, ok := node.(*ir.If); return ok }
	simple := lowerProgramClean(t, `function f(n: number): string {
  switch (n) {
    case 1:
      return "one";
    case 2:
    case 3:
      return "few";
    default:
      return "many";
  }
}
console.log(f(2));
`)
	if fors, ifs := count(simple, isFor), count(simple, isIf); fors != 0 || ifs != 2 {
		t.Errorf("a switch of returns lowered to %d loops and %d ifs, want 0 and 2", fors, ifs)
	}
	falls := lowerProgramClean(t, `function g(n: number): number {
  let total = 0;
  switch (n) {
    case 1:
      total += 1;
    case 2:
      total += 2;
      break;
    default:
      total += 9;
  }
  return total;
}
console.log(g(1));
`)
	if fors := count(falls, isFor); fors != 1 {
		t.Errorf("a switch that falls through and breaks lowered to %d loops, want the 1 it runs once in", fors)
	}
	nested := lowerProgramClean(t, `function h(xs: number[]): number {
  let odd = 0;
  for (const x of xs) {
    switch (x % 2) {
      case 0:
        continue;
      default:
        if (x > 100) break;
        odd += 1;
    }
  }
  return odd;
}
console.log(h([1, 2, 3]));
`)
	if fors := count(nested, isFor); fors != 1 {
		t.Errorf("a switch with a break in an if lowered to %d run-once loops, want 1", fors)
	}
}

// TestSwitchRefusals: what a switch doesn't do yet, by name.
func TestSwitchRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, want string }{
		{"a name of one clause used in another", "function f(n: number): number {\n  switch (n) {\n    case 1:\n      let q = 1;\n      return q;\n    case 2:\n      q = 2;\n      return q;\n  }\n  return 0;\n}\n",
			"q is declared in one case of the switch and used in another, which is not supported yet: declare it before the switch"},
		{"a discriminant of a union of primitives", "function f(v: string | number): number {\n  switch (v) {\n    case 1:\n      return 1;\n  }\n  return 0;\n}\n",
			"a union of a string and a number is not supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
