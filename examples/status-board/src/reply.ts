// Reply is what a route answers with, as JSON.
export interface Reply {
  status: number;
  body: string;
}

export function reply(status: number, body: string): Reply {
  return { status: status, body: body + "\n" };
}

export function fail(status: number, message: string): Reply {
  return reply(status, JSON.stringify({ error: message }));
}
