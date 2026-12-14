export {};
// A dictionary of a union's members, read into a const and tested: a key
// it lacks is undefined, as a dictionary of objects' is.
type Kind = { readonly kind: "page"; readonly title: string } | { readonly kind: "redirect"; readonly to: string };
const pages: Readonly<Record<string, Kind>> = {
  home: { kind: "page", title: "Home" },
  old: { kind: "redirect", to: "home" },
};
function describe(k: Kind): string {
  return k.kind === "page" ? `page ${k.title}` : `to ${k.to}`;
}
function byTest(name: string): string {
  const page = pages[name];
  return page ? describe(page) : "missing";
}
function byIf(name: string): string {
  const page = pages[name];
  if (page) {
    return page.kind;
  }
  return "missing";
}
function byCompare(name: string): string {
  const page = pages[name];
  return page !== undefined ? describe(page) : "missing";
}
function inJSON(name: string): string {
  const page = pages[name];
  return JSON.stringify({ page: page ? describe(page) : null });
}
for (const name of ["home", "old", "nope"]) {
  console.log([byTest(name), byIf(name), byCompare(name), inJSON(name)]);
}

// Tables of functions: frozen consts, called through.
type Handlers = Readonly<Record<string, (name: string) => string>>;
type Format = { readonly wrap: (s: string) => string; readonly sep: string };
const prefix = "<";
function shout(name: string): string {
  return name.toUpperCase();
}
const quiet = (name: string) => name.toLowerCase();
const handlers: Handlers = {
  plain: (name) => name,
  shout,
  quiet,
  tagged: (name) => `${prefix}${name}>`,
  nested: (name) => handlers.shout(name) + "!",
};
const format: Format = { wrap(s) { return `[${s}]`; }, sep: "," };
const steps: readonly ((n: number) => number)[] = [(n) => n + 1, (n) => n * 2, function (n) { return n - 3; }];
const nest = { inner: { go: () => "deep" }, n: 1 } as const;
const out: string[] = [];
for (const how of Object.keys(handlers)) {
  out.push(how in handlers ? format.wrap(handlers[how]("Ab")) : "none");
}
console.log(out.join(format.sep));
let n = 5;
for (const step of steps) {
  n = step(n);
}
console.log(n, nest.inner.go(), nest.n, "missing" in handlers);
