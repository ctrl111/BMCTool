<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Input,
  Select,
  Space,
  Tag,
  message,
} from "ant-design-vue";
import { ApiOutlined } from "@ant-design/icons-vue";
import {
  debugRequest,
  normalizeODataPath,
  prettyJSON,
  type Exchange,
} from "../api";
import { useRedfishSession } from "../composables/useRedfishSession";
import { goToPage } from "../navigation";

const QUICK_PATHS = [
  { label: "Root", path: "/redfish/v1/" },
  { label: "Systems", path: "/redfish/v1/Systems/" },
  { label: "Processors", path: "/redfish/v1/Systems/1/Processors" },
  { label: "Memory", path: "/redfish/v1/Systems/1/Memory" },
  { label: "Storage", path: "/redfish/v1/Systems/1/Storage" },
  { label: "PCIe", path: "/redfish/v1/Systems/1/PCIeDevices" },
  { label: "Chassis", path: "/redfish/v1/Chassis/" },
  { label: "Managers", path: "/redfish/v1/Managers/" },
  { label: "Sessions", path: "/redfish/v1/SessionService/" },
  { label: "Accounts", path: "/redfish/v1/AccountService/" },
  { label: "Update", path: "/redfish/v1/UpdateService/" },
];

const {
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
} = useRedfishSession();

const sending = ref(false);
const method = ref("GET");
const path = ref("/redfish/v1/");
const body = ref("");
const exchange = ref<Exchange | null>(null);

const responsePretty = computed(() =>
  exchange.value ? prettyJSON(exchange.value.responseBody) : "",
);

type BodySeg = { type: "text"; text: string } | { type: "link"; text: string; path: string };

const responseBodySegs = computed((): BodySeg[] => {
  const raw = responsePretty.value;
  if (!raw) return [];
  const re = /"(@odata\.id)"\s*:\s*"([^"]+)"/g;
  const segs: BodySeg[] = [];
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(raw)) !== null) {
    if (m.index > last) {
      segs.push({ type: "text", text: raw.slice(last, m.index) });
    }
    const odataPath = normalizeODataPath(m[2]);
    segs.push({ type: "text", text: `"${m[1]}": "` });
    segs.push({ type: "link", text: m[2], path: odataPath });
    segs.push({ type: "text", text: `"` });
    last = m.index + m[0].length;
  }
  if (last < raw.length) {
    segs.push({ type: "text", text: raw.slice(last) });
  }
  return segs.length ? segs : [{ type: "text", text: raw }];
});

const headersText = computed(() => {
  if (!exchange.value) return "";
  return Object.entries(exchange.value.responseHeaders || {})
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n");
});

async function onConnect() {
  exchange.value = null;
  try {
    await connect();
    path.value = "/redfish/v1/";
  } catch {
    // connect already toasted
  }
}

async function onDisconnect() {
  await disconnect();
  exchange.value = null;
}

async function send() {
  if (!session.value) {
    message.warning("请先连接 BMC");
    return;
  }
  sending.value = true;
  try {
    const m = method.value.toUpperCase();
    const skipBody = m === "GET" || m === "HEAD" || m === "DELETE";
    exchange.value = await debugRequest(session.value.id, {
      method: method.value,
      path: path.value,
      body: skipBody ? "" : body.value,
    });
    if (exchange.value.error) {
      message.error(exchange.value.error);
    } else if (exchange.value.warning) {
      message.warning(exchange.value.warning);
    }
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    sending.value = false;
  }
}

async function useQuickPath(p: string) {
  path.value = p;
  method.value = "GET";
  if (session.value) {
    await send();
  }
}

async function followOData(odataPath: string) {
  path.value = odataPath;
  method.value = "GET";
  await send();
}

function formatBody() {
  const raw = body.value.trim();
  if (!raw) {
    message.warning("Body 为空");
    return;
  }
  try {
    body.value = JSON.stringify(JSON.parse(raw), null, 2);
    message.success("已格式化");
  } catch {
    message.error("Body 不是合法 JSON");
  }
}

async function copyText(text: string, label: string) {
  if (!text) {
    message.warning(`没有可复制的${label}`);
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    message.success(`已复制${label}`);
  } catch {
    message.error("复制失败");
  }
}

function onPathKeydown(e: KeyboardEvent) {
  if (e.key === "Enter" && !e.isComposing) {
    e.preventDefault();
    void send();
  }
}

onMounted(async () => {
  await hydrate();
  const saved = sessionStorage.getItem("bmctool.redfish.path");
  if (saved) {
    path.value = saved;
    sessionStorage.removeItem("bmctool.redfish.path");
  }
});
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon"><ApiOutlined /></div>
      <div class="rf-head-main">
        <h1>Redfish 调试</h1>
        <p>连接 BMC，发送原始请求并查看完整 Headers / Body，验证接口是否可用</p>
      </div>
      <div class="rf-head-actions">
        <Button size="small" type="primary" ghost @click="goToPage('inventory')">
          打开硬件信息
        </Button>
      </div>
    </div>
    <div class="page-body">
      <div class="redfish-layout">
        <div class="redfish-side">
          <Card title="连接" size="small">
            <div class="redfish-form">
              <div>
                <div class="muted-text field-label">BMC 地址</div>
                <Input v-model:value="baseUrl" :disabled="!!session" placeholder="https://bmc-ip" />
              </div>
              <div>
                <div class="muted-text field-label">用户名</div>
                <Input v-model:value="username" :disabled="!!session" />
              </div>
              <div>
                <div class="muted-text field-label">密码</div>
                <Input.Password v-model:value="password" :disabled="!!session" />
              </div>
              <div>
                <div class="muted-text field-label">认证方式</div>
                <Select
                  v-model:value="auth"
                  style="width: 100%"
                  :disabled="!!session"
                  :options="[
                    { value: 'session', label: 'Session（推荐）' },
                    { value: 'basic', label: 'Basic（浪潮等可能无效）' },
                  ]"
                />
              </div>
              <div class="muted-text" style="font-size: 12px; line-height: 1.5">
                浪潮等 BMC 常忽略 Basic，请优先用 Session；选 Basic 时若失败会自动改试 Session。
              </div>
              <Checkbox v-model:checked="insecure" :disabled="!!session">
                忽略 TLS 证书错误
              </Checkbox>
              <Space>
                <Button type="primary" :loading="connecting" :disabled="!!session" @click="onConnect">
                  连接
                </Button>
                <Button danger :disabled="!session" @click="onDisconnect">断开</Button>
              </Space>
              <div v-if="session" class="muted-text session-meta">
                <div>会话：{{ session.id }}</div>
                <div>目标：{{ session.baseUrl }}</div>
                <div v-if="rootSummary">Root：{{ rootSummary }}</div>
              </div>
            </div>
          </Card>

          <Card title="说明" size="small">
            <div class="muted-text" style="font-size: 12px; line-height: 1.6">
              本页用于调试原始 Redfish 接口。CPU / 内存 / 硬盘 / PCIe 等资产请到
              <a href="#" @click.prevent="goToPage('inventory')">硬件信息</a>
              页读取与展示；两侧共用同一 BMC 会话。
            </div>
          </Card>
        </div>

        <Card title="请求" size="small" class="redfish-main">
          <div class="quick-paths">
            <span class="muted-text field-label">快捷路径</span>
            <div class="quick-path-list">
              <button
                v-for="q in QUICK_PATHS"
                :key="q.path"
                type="button"
                class="quick-path-chip"
                :class="{ active: path === q.path }"
                :disabled="!session || sending"
                @click="useQuickPath(q.path)"
              >
                {{ q.label }}
              </button>
            </div>
          </div>

          <Space wrap class="req-bar">
            <Select
              v-model:value="method"
              style="width: 110px"
              :options="['GET', 'POST', 'PATCH', 'PUT', 'DELETE'].map((v) => ({ value: v, label: v }))"
            />
            <Input
              v-model:value="path"
              class="mono path-input"
              placeholder="/redfish/v1"
              @keydown="onPathKeydown"
            />
            <Button type="primary" :loading="sending" :disabled="!session" @click="send">发送</Button>
          </Space>

          <div class="body-toolbar">
            <div class="muted-text field-label">Body（可选）</div>
            <Space>
              <Button size="small" @click="formatBody">格式化 JSON</Button>
            </Space>
          </div>
          <Input.TextArea
            v-model:value="body"
            class="mono"
            :rows="4"
            placeholder='{"ResetType":"GracefulRestart"}'
          />

          <div v-if="exchange" class="exchange-meta">
            <Tag
              :color="
                exchange.error
                  ? 'error'
                  : exchange.warning
                    ? 'warning'
                    : exchange.statusCode >= 200 && exchange.statusCode < 300
                      ? 'success'
                      : 'error'
              "
            >
              {{ exchange.status || exchange.statusCode || "ERR" }}
            </Tag>
            <Tag>{{ exchange.durationMs }} ms</Tag>
            <span class="mono muted-text">{{ exchange.finalUrl || exchange.url }}</span>
            <Alert
              v-if="exchange.error"
              type="error"
              show-icon
              style="margin-top: 8px"
              :message="exchange.error"
            />
            <Alert
              v-else-if="exchange.warning"
              type="warning"
              show-icon
              style="margin-top: 8px"
              :message="exchange.warning"
            />
          </div>

          <div class="resp-grid">
            <div>
              <div class="resp-head">
                <span class="muted-text">响应 Headers</span>
                <Button size="small" :disabled="!headersText" @click="copyText(headersText, ' Headers')">
                  复制
                </Button>
              </div>
              <pre class="pre-box mono">{{ headersText || "发送请求后显示" }}</pre>
            </div>
            <div>
              <div class="resp-head">
                <span class="muted-text">响应 Body（可点击 @odata.id）</span>
                <Button
                  size="small"
                  :disabled="!responsePretty"
                  @click="copyText(responsePretty, ' Body')"
                >
                  复制
                </Button>
              </div>
              <pre v-if="!responsePretty" class="pre-box mono">发送请求后显示</pre>
              <pre v-else class="pre-box mono odata-body"><template
                v-for="(seg, i) in responseBodySegs"
                :key="i"
              ><a
                v-if="seg.type === 'link'"
                href="#"
                class="odata-link"
                @click.prevent="followOData(seg.path)"
              >{{ seg.text }}</a><span v-else>{{ seg.text }}</span></template></pre>
            </div>
          </div>
        </Card>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rf-head-main {
  flex: 1;
  min-width: 0;
}

.rf-head-actions {
  margin-left: auto;
}

.redfish-side {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.redfish-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.field-label {
  margin-bottom: 4px;
}

.session-meta {
  font-size: 12px;
  line-height: 1.6;
}

.quick-paths {
  margin-bottom: 10px;
}

.quick-path-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.quick-path-chip {
  border: 1px solid #d9d9d9;
  background: #fff;
  border-radius: 4px;
  padding: 2px 10px;
  font-size: 12px;
  cursor: pointer;
  color: #374151;
}

.quick-path-chip:hover:not(:disabled) {
  border-color: #1677ff;
  color: #1677ff;
}

.quick-path-chip.active {
  border-color: #1677ff;
  color: #1677ff;
  background: #e6f4ff;
}

.quick-path-chip:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.req-bar {
  margin-bottom: 10px;
  width: 100%;
}

.path-input {
  width: min(420px, 100%);
}

.body-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
}

.exchange-meta {
  margin: 10px 0;
}

.resp-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.resp-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.odata-body {
  white-space: pre-wrap;
}

.odata-link {
  color: #69b1ff;
  text-decoration: underline;
  word-break: break-all;
}

.odata-link:hover {
  color: #91caff;
}

@media (max-width: 1100px) {
  .resp-grid {
    grid-template-columns: 1fr;
  }
}
</style>
