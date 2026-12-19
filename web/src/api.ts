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
  finalUrl?: string;
  requestHeaders: Record<string, string>;
  requestBody?: string;
  statusCode: number;
  status: string;
  responseHeaders: Record<string, string>;
  responseBody: string;
  durationMs: number;
  error?: string;
  warning?: string;
};

export type Overview = {
  redfishVersion?: string;
  uuid?: string;
  name?: string;
  product?: string;
  vendor?: string;
  system?: {
    id?: string;
    name?: string;
    model?: string;
    manufacturer?: string;
    serialNumber?: string;
    powerState?: string;
    biosVersion?: string;
    statusHealth?: string;
    path?: string;
  };
  chassis?: {
    id?: string;
    name?: string;
    chassisType?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    statusHealth?: string;
    path?: string;
  };
  manager?: {
    id?: string;
    name?: string;
    managerType?: string;
    firmwareVersion?: string;
    model?: string;
    statusHealth?: string;
    ipv4?: string;
    macAddress?: string;
    path?: string;
  };
  warnings?: string[];
};

export type Inventory = {
  systemPath?: string;
  chassisPath?: string;
  processors?: Array<{
    id?: string;
    name?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    partNumber?: string;
    processorType?: string;
    socket?: string;
    totalCores?: number;
    totalThreads?: number;
    maxSpeedMHz?: number;
    statusHealth?: string;
    path?: string;
  }>;
  memoryModules?: Array<{
    id?: string;
    name?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    partNumber?: string;
    capacityMiB?: number;
    memoryDeviceType?: string;
    operatingSpeedMhz?: number;
    deviceLocator?: string;
    statusHealth?: string;
    path?: string;
  }>;
  memorySummary?: {
    totalMiB?: number;
    moduleCount?: number;
  };
  drives?: Array<{
    id?: string;
    name?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    partNumber?: string;
    mediaType?: string;
    protocol?: string;
    capacityBytes?: number;
    statusHealth?: string;
    path?: string;
  }>;
  pcieDevices?: Array<{
    id?: string;
    name?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    partNumber?: string;
    deviceClass?: string;
    deviceType?: string;
    firmwareVersion?: string;
    statusHealth?: string;
    path?: string;
  }>;
  networkAdapters?: Array<{
    id?: string;
    name?: string;
    manufacturer?: string;
    model?: string;
    serialNumber?: string;
    partNumber?: string;
    macAddress?: string;
    statusHealth?: string;
    path?: string;
  }>;
  warnings?: string[];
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

export async function fetchOverview(id: string): Promise<Overview> {
  const res = await fetch(`/api/v1/redfish/sessions/${id}/overview`);
  return parse<Overview>(res);
}

export async function fetchInventory(id: string): Promise<Inventory> {
  const res = await fetch(`/api/v1/redfish/sessions/${id}/inventory`);
  return parse<Inventory>(res);
}

export function prettyJSON(raw: string): string {
  if (!raw.trim()) return "";
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

/** Turn @odata.id (absolute or relative) into a Redfish request path. */
export function normalizeODataPath(raw: string): string {
  const s = raw.trim();
  if (!s) return "";
  if (s.startsWith("http://") || s.startsWith("https://")) {
    try {
      const u = new URL(s);
      return u.pathname + u.search;
    } catch {
      return s;
    }
  }
  return s.startsWith("/") ? s : `/${s}`;
}
