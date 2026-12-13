export {};
type User = { id: number; name: string };
async function user(id: number): Promise<User> {
  await new Promise<void>((resolve) => setTimeout(resolve, 2));
  return { id, name: `u${id}` };
}
async function count(): Promise<number> {
  return 3;
}
async function title(fail: boolean): Promise<string> {
  if (fail) {
    throw new Error("no title");
  }
  return "t";
}
const whole = await Promise.all([user(1), count(), title(false), 5]);
console.log(whole, whole[0].name, whole[1] + whole[3], whole.length);
const [u, c] = whole;
console.log(u, c);
async function load(fail: boolean): Promise<[User, string]> {
  return Promise.all([user(2), title(fail)]);
}
console.log(await load(false));
try {
  await load(true);
} catch (e) {
  console.log(e instanceof Error ? e.message : "?");
}
const pending = Promise.all([count(), title(false)]);
const order: string[] = [];
async function watch(): Promise<void> {
  const r = await pending;
  order.push(`all ${r[0]}`);
}
async function tick(name: string, n: number): Promise<void> {
  for (let i = 0; i < n; i++) {
    await Promise.resolve();
    order.push(`${name}${i}`);
  }
}
await Promise.all([watch(), tick("a", 4), tick("b", 4)]);
console.log(order);
