// gen-dict-goldens.mjs: what Node 24.18 makes of a fixed, deterministic set
// of scripts run on a plain object used as a dictionary (S2 plan D2), so the
// runtime's dict.go is held to it. Each line is one script:
//
//   {"ops":[…],"inspect":…,"json":…}
//
// where an op is ["s",key,value] for `d[key] = value`, ["d",key] for
// `delete d[key]`, ["g",key,value-or-null] for `d[key]` (null: undefined),
// ["h",key,bool] for `key in d`, and ["l",[[key,value],…]] for
// Object.entries(d); and inspect and json are util.inspect and
// JSON.stringify of the dictionary at the script's end.
//
// The keys are the edges of V8's integer-index test (s2-node R1) beside
// ordinary ones, so that every script orders, deletes and re-adds both kinds.
//
// The last line is what an object inherits and what `__proto__` does (R5–R7,
// R28): {"in":[[name,bool],…],"assigned":…,"computed":…,"computedJSON":…}, for
// `name in {}` of each name, util.inspect of a dictionary after
// `d["__proto__"] = 1; d.a = 2`, and util.inspect and JSON.stringify of
// `{ ["__proto__"]: 1, a: 2 }`.
//
//   node gen-dict-goldens.mjs > dict-goldens.jsonl
import util from 'node:util';

// mulberry32: a fixed generator, so the file is the same on every run.
let seed = 0x5eed2;
function rand(n) {
  seed = (seed + 0x6d2b79f5) | 0;
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return (((t ^ (t >>> 14)) >>> 0) % n);
}

const edge = ['0', '1', '2', '10', '01', '-1', '-0', '+1', '1.5', '1e3', ' 1', '1 ', '0x10', '',
  '4294967294', '4294967295', '4294967296', '9007199254740993', 'Infinity', 'NaN', 'a', 'b', 'z',
  'toStringx', 'é', '00', '007', '42949672940', 'a b', 'a-b', '$x', '_y', "it's", '__proto__x'];

for (let s = 0; s < 400; s++) {
  const pool = [...edge];
  for (let i = 0; i < 20; i++) pool.push('k' + rand(30), String(rand(50)));
  const d = {};
  const ops = [];
  const n = 5 + rand(s % 4 === 0 ? 30 : 120);
  // One script in five deletes more than it sets, so that most of what it
  // added is gone and added again.
  const sets = s % 5 === 1 ? 7 : 10;
  for (let i = 0; i < n; i++) {
    const k = pool[rand(pool.length)];
    const x = rand(20);
    if (x < sets) { d[k] = i + 1; ops.push(['s', k, i + 1]); }
    else if (x < 15) { delete d[k]; ops.push(['d', k]); }
    else if (x < 17) ops.push(['g', k, Object.hasOwn(d, k) ? d[k] : null]);
    else if (x < 19) ops.push(['h', k, k in d]);
    else ops.push(['l', Object.entries(d)]);
  }
  ops.push(['l', Object.entries(d)]);
  console.log(JSON.stringify({ ops, inspect: util.inspect(d), json: JSON.stringify(d) }));
}

const names = [...Object.getOwnPropertyNames(Object.prototype), 'valueOg', 'toStrin', 'toStringx', 'a', '',
  'propertyIsEnumerablf', 'length', 'prototype', 'hasOwn'];
const inherited = names.map((name) => [name, name in {}]); // pairs: an object would drop `__proto__`
const assigned = {};
assigned['__proto__'] = 1;
assigned.a = 2;
const key = '__proto__';
const computed = { [key]: 1, a: 2 };
console.log(JSON.stringify({ in: inherited, assigned: util.inspect(assigned), computed: util.inspect(computed), computedJSON: JSON.stringify(computed) }));
