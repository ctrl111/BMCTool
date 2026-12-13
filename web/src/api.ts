export type Session = {
  id: string;
  baseUrl: string;
  username: string;
  auth: string;
  insecureSkipVerify: boolean;
  createdAt: string;
  root?: {
    redfishVersion?: string;
    uuid?: string;
    name?: string;
    product?: string;
    vendor?: string;
  };
};

export type Exchange = {
  method: string;
  url: string;
  requestHeaders: Record<string, string>;
  requestBody?: string;
  statusCode: number;
  status: string;
  responseHeaders: Record<string, string>;
  responseBody: string;
  durationMs: number;
  error?: string;
};

async function parse<T>(res: Response): Promise<T> {
  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      throw new Error(text || res.statusText);
    }
  }
  if (!res.ok) {
    const err = (data as { error?: string } | null)?.error;
    throw new Error(err || res.statusText || `HTTP ${res.status}`);
  }
  return data as T;
}

export async function openSession(body: {
  baseUrl: string;
  username: string;
  password: string;
  insecureSkipVerify: boolean;
  auth: string;
}): Promise<Session> {
  const res = await fetch("/api/v1/redfish/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return parse<Session>(res);
}

export async function listSessions(): Promise<Session[]> {
  const res = await fetch("/api/v1/redfish/sessions");
  const data = await parse<{ sessions: Session[] }>(res);
  return data.sessions ?? [];
}

export async function closeSession(id: string): Promise<void> {
  const res = await fetch(`/api/v1/redfish/sessions/${id}`, { method: "DELETE" });
  if (!res.ok && res.status !== 204) {
    await parse(res);
  }
}

export async function debugRequest(
  id: string,
  body: { method: string; path: string; headers?: Record<string, string>; body?: string },
): Promise<Exchange> {
  const res = await fetch(`/api/v1/redfish/sessions/${id}/request`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return parse<Exchange>(res);
}

export function prettyJSON(raw: string): string {
  if (!raw.trim()) return "";
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}
