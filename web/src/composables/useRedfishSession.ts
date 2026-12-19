import { computed, ref } from "vue";
import { message } from "ant-design-vue";
import {
  closeSession as apiCloseSession,
  listSessions,
  openSession as apiOpenSession,
  type Session,
} from "../api";
import { getSettings } from "../api/settings";

const session = ref<Session | null>(null);
const connecting = ref(false);
const baseUrl = ref("https://192.168.1.100");
const username = ref("admin");
const password = ref("");
const insecure = ref(true);
const auth = ref("session");
let hydrated = false;

const rootSummary = computed(() => {
  const root = session.value?.root;
  if (!root) return "";
  return [root.name, root.product, root.vendor, root.redfishVersion]
    .filter(Boolean)
    .join(" · ");
});

async function hydrate() {
  if (hydrated) return;
  hydrated = true;
  try {
    const sessions = await listSessions();
    if (sessions.length > 0) {
      applySession(sessions[0]);
      return;
    }
    const s = await getSettings();
    insecure.value = s.defaultInsecureTls;
  } catch {
    // ignore when API is down
  }
}

function applySession(s: Session) {
  session.value = s;
  baseUrl.value = s.baseUrl;
  username.value = s.username;
  auth.value = s.auth || "session";
  insecure.value = s.insecureSkipVerify;
}

async function connect() {
  connecting.value = true;
  try {
    const s = await apiOpenSession({
      baseUrl: baseUrl.value,
      username: username.value,
      password: password.value,
      insecureSkipVerify: insecure.value,
      auth: auth.value,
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
    await apiCloseSession(session.value.id);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    session.value = null;
  }
}

export function useRedfishSession() {
  return {
    session,
    connecting,
    baseUrl,
    username,
    password,
    insecure,
    auth,
    rootSummary,
    hydrate,
    connect,
    disconnect,
  };
}
