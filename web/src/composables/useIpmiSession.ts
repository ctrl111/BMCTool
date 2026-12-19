import { computed, ref } from "vue";
import { message } from "ant-design-vue";
import {
  closeIpmiSession,
  listIpmiSessions,
  openIpmiSession,
  type IpmiSession,
} from "../api/ipmi";

const session = ref<IpmiSession | null>(null);
const connecting = ref(false);
const host = ref("192.168.1.100");
const port = ref(623);
const username = ref("admin");
const password = ref("");
const iface = ref("lanplus");
let hydrated = false;

const deviceSummary = computed(() => {
  const d = session.value?.device;
  if (!d) return "";
  return [
    d.firmwareVersion ? `FW ${d.firmwareVersion}` : "",
    d.ipmiVersion ? `IPMI ${d.ipmiVersion}` : "",
    d.manufacturerId != null ? `Mfr ${d.manufacturerId}` : "",
    d.productId != null ? `Prod ${d.productId}` : "",
  ]
    .filter(Boolean)
    .join(" · ");
});

async function hydrate() {
  if (hydrated) return;
  hydrated = true;
  try {
    const sessions = await listIpmiSessions();
    if (sessions.length > 0) {
      applySession(sessions[0]);
    }
  } catch {
    // ignore when API is down
  }
}

function applySession(s: IpmiSession) {
  session.value = s;
  host.value = s.host;
  port.value = s.port || 623;
  username.value = s.username;
  iface.value = s.interface || "lanplus";
}

async function connect() {
  connecting.value = true;
  try {
    const s = await openIpmiSession({
      host: host.value,
      port: port.value || 623,
      username: username.value,
      password: password.value,
      interface: iface.value,
    });
    applySession(s);
    message.success("已连接");
    return s;
  } catch (e) {
    session.value = null;
    message.error(e instanceof Error ? e.message : String(e));
    throw e;
  } finally {
    connecting.value = false;
  }
}

async function disconnect() {
  if (!session.value) return;
  try {
    await closeIpmiSession(session.value.id);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    session.value = null;
  }
}

export function useIpmiSession() {
  return {
    session,
    connecting,
    host,
    port,
    username,
    password,
    iface,
    deviceSummary,
    hydrate,
    connect,
    disconnect,
  };
}
