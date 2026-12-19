export type AppSettings = {
  listen: string;
  dataDir: string;
  defaultInsecureTls: boolean;
  credentialStore: "memory" | "os" | string;
  rememberCredentials: boolean;
  configPath: string;
  dataDirAbs?: string;
  activeListen: string;
  restartRequired: boolean;
};

export type SettingsUpdate = {
  listen?: string;
  dataDir?: string;
  defaultInsecureTls?: boolean;
  credentialStore?: string;
  rememberCredentials?: boolean;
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

export async function getSettings(): Promise<AppSettings> {
  const res = await fetch("/api/v1/settings");
  return parse<AppSettings>(res);
}

export async function saveSettings(body: SettingsUpdate): Promise<AppSettings> {
  const res = await fetch("/api/v1/settings", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return parse<AppSettings>(res);
}
