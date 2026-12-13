import type { NicInfo } from "./dhcp";

export type DiscoveryHit = {
  ip: string;
  mac?: string;
  mask?: string;
  cidr?: string;
  source: string;
  hostname?: string;
  note?: string;
  firstSeen: string;
  lastSeen: string;
};

export type DiscoveryLog = {
  time: string;
  level: string;
  message: string;
};

export type DiscoveryStatus = {
  listening: boolean;
  interfaceName: string;
  interfaceIndex: number;
  dhcpListening: boolean;
  hits: DiscoveryHit[];
  logs: DiscoveryLog[];
  warning?: string;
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

export async function getDiscoveryStatus(): Promise<DiscoveryStatus> {
  return parse(await fetch("/api/v1/discovery/status"));
}

export async function listDiscoveryNics(): Promise<NicInfo[]> {
  const data = await parse<{ interfaces: NicInfo[] }>(
    await fetch("/api/v1/discovery/interfaces"),
  );
  return data.interfaces || [];
}

export async function startListen(interfaceName: string): Promise<DiscoveryStatus> {
  return parse(
    await fetch("/api/v1/discovery/listen/start", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ interfaceName }),
    }),
  );
}

export async function stopListen(): Promise<DiscoveryStatus> {
  return parse(await fetch("/api/v1/discovery/listen/stop", { method: "POST" }));
}

export async function clearHits(): Promise<DiscoveryStatus> {
  return parse(await fetch("/api/v1/discovery/hits", { method: "DELETE" }));
}

export type { NicInfo };
