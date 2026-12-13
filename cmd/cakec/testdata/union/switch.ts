const log: string[] = [];
function f(x: string): string {
  const out: string[] = [];
  switch (x) {
    case "a":
      out.push("a");
    case "b":
      out.push("b");
      break;
    case "c": {
      out.push("c");
      return "returned from c";
    }
    default:
      out.push("default");
  }
  return out.join("+");
}
console.log([f("a"), f("b"), f("c"), f("d")]);
function mid(n: number): string {
  const out: string[] = [];
  switch (n) {
    case 1:
      out.push("1");
    default:
      out.push("default");
    case 2:
      out.push("2");
      break;
    case 3:
      out.push("3");
  }
  return out.join("+");
}
console.log([mid(1), mid(2), mid(3), mid(9)]);
function strict(v: number): string {
  switch (v) {
    case 0 / 0:
      return "nan";
    case 0:
      return "zero";
    default:
      return "other";
  }
}
console.log([strict(0 / 0), strict(-0), strict(0), strict(1)]);
function side(name: string): string {
  log.push(name);
  return name;
}
switch (side("b")) {
  case side("a"):
    log.push("body a");
    break;
  case side("b"):
    log.push("body b");
  case side("c"):
    log.push("body c (fallthrough)");
}
console.log(log);
const seen: string[] = [];
for (let i = 0; i < 6; i++) {
  switch (i) {
    case 0:
      continue;
    case 1:
      if (i === 1) break;
      seen.push("never");
      break;
    case 2:
    case 3:
      for (const c of ["x", "y"]) {
        if (c === "y") break;
        seen.push(c + String(i));
      }
      if (i === 3) continue;
      seen.push("after loop " + String(i));
      break;
    default:
      switch (i) {
        case 4:
          continue;
        default:
          seen.push("inner default");
      }
      seen.push("outer after inner");
  }
  seen.push("end " + String(i));
}
console.log(seen);
function kinds(v: boolean | undefined, s: string | null): string {
  switch (v) {
    case true:
      return "true";
    case undefined:
      return "undefined";
  }
  switch (s) {
    case null:
      return "null";
    case "x":
      return "x";
  }
  switch (true) {
    case s.length > 2:
      return "long";
    default:
      return "short";
  }
}
console.log([kinds(true, null), kinds(undefined, "x"), kinds(false, null), kinds(false, "x"), kinds(false, "abc"), kinds(false, "ab")]);
function none(n: number): number {
  let r = 0;
  switch (n) {
    case 1:
      r = 1;
  }
  switch (n) {
  }
  switch (n) {
    default:
      r += 10;
  }
  return r;
}
console.log(none(1), none(2));
type Color = "red" | "green" | "blue";
function hex(c: Color): string {
  switch (c) {
    case "red":
      return "#f00";
    case "green":
      return "#0f0";
    case "blue":
      return "#00f";
  }
}
console.log([hex("red"), hex("blue")]);
async function later(n: number): Promise<string> {
  switch (await Promise.resolve(n)) {
    case 1: {
      const v = await Promise.resolve("one");
      return v;
    }
    case 2:
      try {
        throw new Error("two");
      } catch (e) {
        if (e instanceof Error) return e.message;
        break;
      } finally {
        log.length = 0;
      }
    default:
      return "many";
  }
  return "unreachable";
}
console.log(log.length, await later(1), await later(2), await later(3), log.length);
export {};
