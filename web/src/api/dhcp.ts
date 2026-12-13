export type DhcpConfig = {
  interfaceName: string;
  ipv4: string;
  subnetMask: string;
  gateway: string;
  autoStart: boolean;
  poolStart: string;
  poolEnd: string;
  leaseHours: number;
  dns: string;
  ipv4Only: boolean;
  enableReserve: boolean;
  systemLog: boolean;
};

export type NicAddress = {
  ip: string;
  mask: string;
  cidr: string;
};

export type NicInfo = {
  name: string;
  displayName: string;
  index: number;
  mac: string;
  ipv4s: string[];
  addresses: NicAddress[];
  up: boolean;
};

export type Lease = {
  ip: string;
  mac: string;
  hostname: string;
  vendor: string;
  status: string;
  expireAt: string;
};

export type Reservation = {
  mac: string;
  ip: string;
  note?: string;
};

export type LogEntry = {
  time: string;
  level: string;
  message: string;
};

export type DhcpStatus = {
  running: boolean;
  config: DhcpConfig;
  leases: Lease[];
  reservations?: Reservation[];
  logs: LogEntry[];
  error?: string;
};

export type PingResult = {
  target: string;
  source: string;
  ok: boolean;
  summary: string;
  sent: number;
  received: number;
  lossPct: number;
  avgMs: number;
  raw: string;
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

export async function getDhcpStatus(): Promise<DhcpStatus> {
  return parse(await fetch("/api/v1/dhcp/status"));
}

export async function listNics(): Promise<NicInfo[]> {
  const data = await parse<{ interfaces: NicInfo[] }>(await fetch("/api/v1/dhcp/interfaces"));
  return data.interfaces || [];
}

export async function saveDhcpConfig(cfg: DhcpConfig): Promise<DhcpStatus> {
  return parse(
    await fetch("/api/v1/dhcp/config", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(cfg),
    }),
  );
}

export async function applyDhcp(cfg: DhcpConfig): Promise<DhcpStatus> {
  return parse(
    await fetch("/api/v1/dhcp/apply", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(cfg),
    }),
  );
}

export async function startDhcp(): Promise<DhcpStatus> {
  return parse(await fetch("/api/v1/dhcp/start", { method: "POST" }));
}

export async function stopDhcp(): Promise<DhcpStatus> {
  return parse(await fetch("/api/v1/dhcp/stop", { method: "POST" }));
}

export async function pingTarget(target: string, source: string): Promise<PingResult> {
  return parse(
    await fetch("/api/v1/dhcp/ping", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target, source }),
    }),
  );
}

export async function openExternalUrl(url: string): Promise<void> {
  await parse(
    await fetch("/api/v1/system/open-url", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url }),
    }),
  );
}

export async function deleteLease(mac: string): Promise<DhcpStatus> {
  const enc = encodeURIComponent(mac);
  return parse(await fetch(`/api/v1/dhcp/leases/${enc}`, { method: "DELETE" }));
}

export async function scanPool(): Promise<DhcpStatus> {
  return parse(await fetch("/api/v1/dhcp/scan-pool", { method: "POST" }));
}

export async function upsertReservation(r: Reservation): Promise<DhcpStatus> {
  return parse(
    await fetch("/api/v1/dhcp/reservations", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(r),
    }),
  );
}

export async function deleteReservation(mac: string): Promise<DhcpStatus> {
  const enc = encodeURIComponent(mac);
  return parse(await fetch(`/api/v1/dhcp/reservations/${enc}`, { method: "DELETE" }));
}

export async function clearDhcpLogs(): Promise<DhcpStatus> {
  return parse(await fetch("/api/v1/dhcp/logs", { method: "DELETE" }));
}
