// The server's settings, read once from the environment. Each is a const
// string or number, which never changes, so every request may read it.
export const port: number = Number(process.env.PORT ?? "3000");
export const upstream: string = process.env.UPSTREAM ?? "http://localhost:3001";
export const apiKey: string = process.env.API_KEY ?? "dev-key";
export const deadlineMs: number = Number(process.env.DEADLINE_MS ?? "2000");
