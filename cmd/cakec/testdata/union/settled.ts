export {};
async function work(ms: number, n: number): Promise<number> {
  await new Promise<void>((resolve) => setTimeout(resolve, ms));
  if (n < 0) {
    throw new Error(`boom ${n}`);
  }
  if (n === 0) {
    throw "plain string";
  }
  if (n === 99) {
    throw new TypeError("typed");
  }
  return n * 2;
}
const results = await Promise.allSettled([work(5, 1), work(1, -1), work(3, 21), work(2, 0), work(1, 99), work(0, 7)]);
console.log(results.map((r) => r.status), results[0], results[3]);
console.log(JSON.stringify(results));
for (const r of results) {
  if (r.status === "fulfilled") {
    console.log(r.value + 1);
  } else {
    const why: unknown = r.reason;
    console.log([why instanceof Error ? why.message : why], r.reason instanceof TypeError);
  }
}
const oks = results.filter((r): boolean => r.status === "fulfilled").length;
console.log(oks, results.length);
const ps: Promise<number>[] = [];
console.log(await Promise.allSettled(ps));
const order: string[] = [];
order.push("sync");
async function f(): Promise<void> {
  const rs = await Promise.allSettled([Promise.resolve(1), Promise.reject<number>(new Error("x"))]);
  order.push(`settled ${rs.length}`);
  switch (rs[1].status) {
    case "rejected":
      order.push("rejected");
      break;
    case "fulfilled":
      order.push("fulfilled");
  }
}
const done = f();
await done;
console.log(order);
