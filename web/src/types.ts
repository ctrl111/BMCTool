export type DeviceStatus = "online" | "offline" | "unknown";
export type PowerStatus = "on" | "off" | "unknown";
export type HealthStatus = "ok" | "warning" | "critical" | "unknown";

export type Device = {
  id: string;
  status: DeviceStatus;
  hostname: string;
  note?: string;
  bmcIp: string;
  vendor: string;
  model: string;
  bmcVersion: string;
  power: PowerStatus;
  health: HealthStatus;
  lastOnline: string;
  serial?: string;
  mac?: string;
  redfish: boolean;
  ipmi: boolean;
  uptime?: string;
};
