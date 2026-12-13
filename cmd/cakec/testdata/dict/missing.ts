interface U { name: string }
const users: Record<string, U> = { a: { name: "A" } };
function key(): string { return "nope"; }
try { console.log(users[key()].name); } catch (e) { if (e instanceof TypeError) console.log(1, e.message); }
const s: Record<string, string> = {};
try { console.log(s[key()].length); } catch (e) { if (e instanceof TypeError) console.log(2, e.message); }
try { console.log(s[key()].toUpperCase()); } catch (e) { if (e instanceof TypeError) console.log(3, e.message); }
// A key named as Object.prototype's members are: written, nothing happens
// for __proto__, and the others are keys like any other.
const d: Record<string, number> = {};
function proto(): string { return "__proto__"; }
d[proto()] = 4;
console.log(4, proto() in d);
d["a"] = 1;
d["constructor"] = 2;
console.log(5, d, "toString" in d, "a" in d, d["constructor"]);
delete d["constructor"];
console.log(6, d, d["a"] ?? 0);
