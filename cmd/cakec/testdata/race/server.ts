import { createServer } from "node:http";

type Kind = { readonly kind: "page"; readonly title: string } | { readonly kind: "redirect"; readonly to: string };
type Limit = number | "all" | { readonly per: number };
type Handlers = Readonly<Record<string, (name: string) => string>>;
type Format = { readonly wrap: (s: string) => string; readonly sep: string };

const pages: Readonly<Record<string, Kind>> = {
  home: { kind: "page", title: "Home" },
  about: { kind: "page", title: "About" },
  old: { kind: "redirect", to: "home" },
};
const weights: Readonly<Record<string, number>> = { home: 3, about: 2, old: 1 };
const range = [1, 10] as const;
const pair: readonly [string, number] = ["unit", 7];
const limits: Readonly<Record<string, Limit>> = { home: 5, about: "all", old: { per: 2 } };
const defaults = { lang: "en", page: 1 } as const;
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
};
const format: Format = { wrap(s) { return `[${s}]`; }, sep: "," };
const steps: readonly ((n: number) => number)[] = [(n) => n + 1, (n) => n * 2];

function describe(k: Kind): string {
  switch (k.kind) {
    case "page":
      return `page ${k.title}`;
    case "redirect":
      return `to ${k.to}`;
  }
}

function limitOf(l: Limit | undefined): string {
  if (l === undefined) {
    return "none";
  }
  if (typeof l === "number") {
    return `n${l}`;
  }
  if (typeof l === "string") {
    return l;
  }
  return `per${l.per}`;
}

createServer((req, res) => {
  const url = new URL(req.url ?? "/", "http://localhost");
  const name = url.searchParams.get("page") ?? "home";
  const how = url.searchParams.get("how") ?? "plain";
  const page = pages[name];
  const seen: Record<string, number> = {};
  let total = 0;
  for (const [key, weight] of Object.entries(weights)) {
    seen[key] = weight * range[1];
    total += weight;
  }
  seen[name] = (seen[name] ?? 0) + 1;
  const [unit, size] = pair;
  let n: number = range[0];
  for (const step of steps) {
    n = step(n);
  }
  const mine = { ...defaults, name };
  res.setHeader("content-type", "application/json");
  res.end(JSON.stringify({
    page: page ? describe(page) : "missing",
    name: how in handlers ? format.wrap(handlers[how](name)) : "no handler",
    limit: limitOf(limits[name]),
    keys: Object.keys(pages).join(format.sep),
    known: name in pages,
    seen,
    total,
    unit,
    size,
    n,
    mine,
  }));
}).listen(18080, () => {
  console.log("listening");
});
