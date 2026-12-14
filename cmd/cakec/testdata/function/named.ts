// A function a name may hold, or nothing: a dictionary's read kept in a
// const, an optional parameter, an optional property read out, a let.
// Tested or asserted, it is called by its name.
type Handler = (x: number) => string;

const table: Readonly<Record<string, Handler>> = {
  double: (x: number): string => `double ${x * 2}`,
  square: (x: number): string => `square ${x * x}`,
};

function byTruthiness(k: string): string {
  const h = table[k];
  if (h) {
    return h(1);
  }
  return `no ${k}`;
}

function byUndefined(k: string): string {
  const h = table[k];
  if (h === undefined) {
    return `no ${k}`;
  }
  return h(2);
}

function byConditional(k: string): string {
  const h = table[k];
  return h ? h(3) : `no ${k}`;
}

function byChain(k: string): string {
  const h = table[k];
  return h?.(4) ?? `no ${k}`;
}

for (const k of ["double", "square", "cube"]) {
  console.log([byTruthiness(k), byUndefined(k), byConditional(k), byChain(k)].join(" | "));
}

// An optional parameter: a callback that may not be given.
function each(xs: number[], seen?: (x: number) => void): number {
  let sum = 0;
  for (const x of xs) {
    if (seen) {
      seen(x);
    }
    seen?.(x);
    sum += x;
  }
  return sum;
}

console.log(each([1, 2], (x: number): void => console.log("saw", x)));
console.log(each([3, 4]));

// An optional property, read out and tested.
interface Options {
  label: string;
  done?: (label: string) => string;
}

function finish(o: Options): string {
  const done = o.done;
  if (done !== undefined) {
    return done(o.label);
  }
  return `${o.label}: nothing to do`;
}

console.log(finish({ label: "a", done: (label: string): string => `${label}: done` }));
console.log(finish({ label: "b" }));

// A function's result that may be nothing.
function pick(k: string): Handler | undefined {
  return k === "none" ? undefined : table[k];
}

const picked: Handler | undefined = pick("square");
const none: Handler | undefined = pick("none");
console.log(`${picked?.(6) ?? "nothing"}, ${none?.(6) ?? "nothing"}`);
if (picked !== undefined) {
  console.log(picked(7));
}

// A let, assigned later.
let late: Handler | undefined = undefined;
console.log(late === undefined);
late = table["double"];
if (late) {
  console.log(late(8));
}

// Asserted, and missing: Node's TypeError, thrown once the arguments ran.
function arg(): number {
  console.log("the argument ran");
  return 9;
}

function asserted(k: string): string {
  const h = table[k];
  return h!(arg());
}

console.log(asserted("double"));
try {
  console.log(asserted("cube"));
} catch (e) {
  console.log(e instanceof TypeError, e instanceof Error ? e.message : "");
}

// An async function held by a name.
const jobs: Record<string, (n: number) => Promise<number>> = {
  slow: async (n: number): Promise<number> => {
    await new Promise<void>((resolve) => {
      setTimeout(resolve, 1);
    });
    return n + 1;
  },
};

async function run(k: string): Promise<string> {
  const job = jobs[k];
  if (!job) {
    return `no job ${k}`;
  }
  return `${k} gave ${await job(10)}`;
}

console.log(await run("slow"));
console.log(await run("fast"));

// A local named inside a function its own value holds: chained calls.
type App = { get(path: string): App; routes: string[] };

function make(): App {
  const routes: string[] = [];
  const app: App = {
    routes,
    get(path: string): App {
      routes.push(path);
      return app;
    },
  };
  return app;
}

function selves(): string {
  const fs: (() => number)[] = [(): number => fs.length];
  const d: Record<string, () => string[]> = { keys: (): string[] => Object.keys(d) };
  return `${fs[0]()} ${d.keys().join()}`;
}

console.log(`${make().get("/a").get("/b").routes.join(" ")} ${selves()}`);

export {};
