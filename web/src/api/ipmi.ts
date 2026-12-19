export type IpmiDevice = {
  deviceId?: number;
  deviceRevision?: number;
  firmwareVersion?: string;
  ipmiVersion?: string;
  manufacturerId?: number;
  productId?: number;
  deviceAvailable?: boolean;
  provideDeviceSdrs?: boolean;
  supportChassis?: boolean;
  supportSel?: boolean;
  supportSdrRepo?: boolean;
  supportSensor?: boolean;
  supportFru?: boolean;
};

export type IpmiSession = {
  id: string;
  host: string;
  port: number;
  address: string;
  username: string;
  interface: string;
  createdAt: string;
  device?: IpmiDevice;
};

export type ChassisStatus = {
  powerIsOn: boolean;
  powerState: string;
  powerRestorePolicy?: string;
  powerControlFault?: boolean;
  powerFault?: boolean;
  powerOverload?: boolean;
  interLock?: boolean;
  acFailed?: boolean;
  coolingFanFault?: boolean;
  driveFault?: boolean;
  chassisIntrusionActive?: boolean;
  frontPanelLockout?: boolean;
};

export type SensorReading = {
  number: number;
  name: string;
  type: string;
  unit: string;
  hasAnalogReading: boolean;
  notPresent: boolean;
  readingAvailable: boolean;
  raw?: number;
  value?: number | null;
  thresholdStatus?: string;
  lnc?: number | null;
  lcr?: number | null;
  lnr?: number | null;
  unc?: number | null;
  ucr?: number | null;
  unr?: number | null;
};

export type SelInfo = {
  version?: string;
  entries?: number;
  freeBytes?: number;
  recentAdditionTime?: string;
  recentEraseTime?: string;
  overflow?: boolean;
  deleteSupported?: boolean;
};

export type SelEntry = {
  recordId: number;
  recordType: string;
  timestamp?: string;
  sensorType?: string;
  sensorNumber?: number;
  sensorName?: string;
  eventDir?: string;
  eventReading?: string;
  description?: string;
  severity?: string;
  manufacturerId?: number;
};

export type PowerAction = "on" | "off" | "cycle" | "reset" | "soft" | "diag";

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

export async function openIpmiSession(body: {
  host: string;
  port?: number;
  username: string;
  password: string;
  interface?: string;
}): Promise<IpmiSession> {
  const res = await fetch("/api/v1/ipmi/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return parse<IpmiSession>(res);
}

export async function listIpmiSessions(): Promise<IpmiSession[]> {
  const res = await fetch("/api/v1/ipmi/sessions");
  const data = await parse<{ sessions: IpmiSession[] }>(res);
  return data.sessions ?? [];
}

export async function closeIpmiSession(id: string): Promise<void> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}`, { method: "DELETE" });
  if (!res.ok && res.status !== 204) {
    await parse(res);
  }
}

export async function fetchChassis(id: string): Promise<ChassisStatus> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}/chassis`);
  return parse<ChassisStatus>(res);
}

export async function chassisControl(
  id: string,
  action: PowerAction,
): Promise<{ ok: boolean; action: string; chassis?: ChassisStatus }> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}/chassis/control`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ action }),
  });
  return parse(res);
}

export async function fetchSensors(id: string): Promise<SensorReading[]> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}/sensors`);
  const data = await parse<{ sensors: SensorReading[] }>(res);
  return data.sensors ?? [];
}

export async function fetchSel(
  id: string,
): Promise<{ info?: SelInfo; entries: SelEntry[] }> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}/sel`);
  return parse(res);
}

export async function fetchDevice(id: string): Promise<IpmiDevice> {
  const res = await fetch(`/api/v1/ipmi/sessions/${id}/device`);
  return parse<IpmiDevice>(res);
}
