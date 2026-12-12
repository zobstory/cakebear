// The upstream the fan-out server calls: a stub weather service, three JSON
// endpoints over a frozen table of cities. It is a program of its own, built
// from this directory's tsconfig.json, and Node runs the same source:
//
//   cakec build -p examples/fanout-server/upstream && examples/fanout-server/upstream/bin/upstream
//   node examples/fanout-server/upstream/main.ts
//
//   curl 'localhost:3001/v1/forecast?city=oslo&days=2'   # a city's days
//   curl 'localhost:3001/v1/alerts?city=lima'            # its alerts
//   curl 'localhost:3001/v1/air?city=oslo'               # its air quality
//   curl 'localhost:3001/v1/air?city=tromso'             # 404: no station
//   curl 'localhost:3001/v1/forecast?city=faultline'     # 500, always
//   curl 'localhost:3001/v1/forecast?city=glacier'       # answers after SLOW_MS
//
// PORT (3001) and SLOW_MS (5000) come from the environment.
import { createServer } from "node:http";

interface Day {
  readonly day: string;
  readonly high: number;
  readonly low: number;
  readonly sky: string;
}

interface Alert {
  readonly level: number;
  readonly text: string;
}

interface City {
  readonly id: string;
  readonly name: string;
  readonly country: string;
  readonly station: string;
  readonly days: readonly Day[];
  readonly alerts: readonly Alert[];
  readonly aqi: number | null;
}

const cities: readonly City[] = [
  {
    id: "oslo",
    name: "Oslo",
    country: "NO",
    station: "ENGM",
    days: [
      { day: "Mon", high: 4, low: -2, sky: "snow" },
      { day: "Tue", high: 2.5, low: -5, sky: "clear" },
      { day: "Wed", high: 6, low: 0, sky: "cloud" },
      { day: "Thu", high: 7, low: 1.5, sky: "rain" },
    ],
    alerts: [{ level: 2, text: "Ice on roads" }],
    aqi: 17,
  },
  {
    id: "lima",
    name: "Lima",
    country: "PE",
    station: "SPJC",
    days: [
      { day: "Mon", high: 24, low: 19, sky: "cloud" },
      { day: "Tue", high: 25.5, low: 19.5, sky: "sun" },
      { day: "Wed", high: 23, low: 18, sky: "fog" },
      { day: "Thu", high: 24, low: 18.5, sky: "sun" },
    ],
    alerts: [
      { level: 1, text: "Coastal fog" },
      { level: 3, text: "High surf: stay off the \"Costa Verde\"" },
    ],
    aqi: 88,
  },
  {
    id: "tromso",
    name: "Tromsø",
    country: "NO",
    station: "ENTC",
    days: [
      { day: "Mon", high: -3, low: -9, sky: "snow ❄" },
      { day: "Tue", high: -1, low: -7.5, sky: "clear" },
      { day: "Wed", high: 0, low: -6, sky: "snow ❄" },
      { day: "Thu", high: -4, low: -11, sky: "clear" },
    ],
    alerts: [],
    aqi: null,
  },
  {
    id: "glacier",
    name: "Glacier",
    country: "IS",
    station: "BIRK",
    days: [{ day: "Mon", high: 1, low: -1, sky: "cloud" }],
    alerts: [],
    aqi: 3,
  },
];

const port: number = Number(process.env.PORT ?? "3001");
const slowMs: number = Number(process.env.SLOW_MS ?? "5000");

interface Reply {
  status: number;
  body: string;
}

function fail(status: number, message: string): Reply {
  return { status: status, body: JSON.stringify({ error: message }) };
}

function band(aqi: number): string {
  if (aqi <= 50) {
    return "good";
  }
  return aqi <= 100 ? "moderate" : "poor";
}

// answer is the reply to one GET: a city's forecast, alerts or air quality.
function answer(path: string, id: string, days: number): Reply {
  if (id === "faultline" && path === "/v1/forecast") {
    return fail(500, "station offline");
  }
  const city: City | undefined = cities.find((c: City): boolean => c.id === id);
  if (!city) {
    return fail(404, `no city ${id}`);
  }
  if (path === "/v1/forecast") {
    return {
      status: 200,
      body: JSON.stringify({ city: city.name, country: city.country, station: city.station, days: city.days.slice(0, days) }),
    };
  }
  if (path === "/v1/alerts") {
    return { status: 200, body: JSON.stringify({ alerts: city.alerts }) };
  }
  if (path === "/v1/air") {
    const aqi: number | null = city.aqi;
    if (aqi === null) {
      return fail(404, `no air station in ${city.name}`);
    }
    return { status: 200, body: JSON.stringify({ aqi: aqi, band: band(aqi) }) };
  }
  return fail(404, `no route ${path}`);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

createServer(async (req, res) => {
  const here = new URL(req.url, "http://upstream");
  const id: string = here.searchParams.get("city") ?? "";
  const days: number = Number(here.searchParams.get("days") ?? "3");
  if (id === "glacier") {
    await sleep(slowMs);
  }
  const reply: Reply = answer(here.pathname, id, days);
  res.setHeader("Content-Type", "application/json");
  res.writeHead(reply.status);
  res.end(reply.body);
}).listen(port, () => {
  console.log(`upstream listening on http://localhost:${port}`);
});
