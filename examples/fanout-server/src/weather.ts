import { apiKey, upstream } from "./config.ts";

// What the upstream answers with, as far as this server reads it. A cast
// into one of these is checked: a body that doesn't fit throws at the cast.
// Keys a type doesn't name, the forecast's station, are kept.
export interface Day {
  day: string;
  high: number;
  low: number;
  sky: string;
}

export interface Forecast {
  city: string;
  country: string;
  days: Day[];
}

export interface Air {
  aqi: number;
  band: string;
}

// Alerts is what this server makes of the upstream's alerts.
export interface Alerts {
  count: number;
  worst: number;
  texts: string[];
}

// endpoint is one of the upstream's, for a city.
function endpoint(path: string, city: string): URL {
  const u = new URL(path, upstream);
  u.searchParams.set("city", city);
  return u;
}

// get asks the upstream, under the request's deadline.
function get(u: URL, signal: AbortSignal): Promise<Response> {
  return fetch(u, { headers: { accept: "application/json", "x-api-key": apiKey }, signal: signal });
}

// forecast is a city's next days, or null for a city the upstream doesn't
// know. Any other failure is thrown.
export async function forecast(city: string, days: number, signal: AbortSignal): Promise<Forecast | null> {
  const u = endpoint("/v1/forecast", city);
  u.searchParams.set("days", String(days));
  const r = await get(u, signal);
  if (r.status === 404) {
    return null;
  }
  if (!r.ok) {
    throw new Error(`the forecast for ${city} answered ${r.status}`);
  }
  const found: Forecast = await r.json();
  return found;
}

// air is a city's air quality, or null where the upstream has no station.
export async function air(city: string, signal: AbortSignal): Promise<Air | null> {
  const r = await get(endpoint("/v1/air", city), signal);
  if (r.status === 404) {
    return null;
  }
  if (!r.ok) {
    throw new Error(`the air quality for ${city} answered ${r.status}`);
  }
  const found: Air = await r.json();
  return found;
}

// alerts counts a city's alerts and finds the worst. It reads the body by
// narrowing, taking what it understands and passing over the rest, where a
// cast would refuse the whole body.
export async function alerts(city: string, signal: AbortSignal): Promise<Alerts> {
  const found: Alerts = { count: 0, worst: 0, texts: [] };
  const r = await get(endpoint("/v1/alerts", city), signal);
  if (r.status === 404) {
    return found;
  }
  if (!r.ok) {
    throw new Error(`the alerts for ${city} answered ${r.status}`);
  }
  const data: unknown = await r.json();
  if (typeof data === "object" && data !== null && "alerts" in data) {
    const list: unknown = data.alerts;
    if (Array.isArray(list)) {
      for (let i = 0; i < list.length; i++) {
        const alert: unknown = list[i];
        if (typeof alert === "object" && alert !== null && "level" in alert && "text" in alert) {
          const level: unknown = alert.level;
          const text: unknown = alert.text;
          if (typeof level === "number" && typeof text === "string") {
            found.count++;
            found.worst = level > found.worst ? level : found.worst;
            found.texts.push(text);
          }
        }
      }
    }
  }
  return found;
}
