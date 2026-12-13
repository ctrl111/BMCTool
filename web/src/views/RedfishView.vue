<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Button,
  Card,
  Checkbox,
  Input,
  Select,
  Space,
  Tag,
  message,
} from "ant-design-vue";
import {
  closeSession,
  debugRequest,
  listSessions,
  openSession,
  prettyJSON,
  type Exchange,
  type Session,
} from "../api";

const baseUrl = ref("https://192.168.1.100");
const username = ref("admin");
const password = ref("");
const insecure = ref(true);
const auth = ref("basic");

const session = ref<Session | null>(null);
const connecting = ref(false);
const sending = ref(false);

const method = ref("GET");
const path = ref("/redfish/v1");
const body = ref("");
const exchange = ref<Exchange | null>(null);

const rootSummary = computed(() => {
  const root = session.value?.root;
  if (!root) return "";
  return [root.name, root.product, root.vendor, root.redfishVersion]
    .filter(Boolean)
    .join(" · ");
});

const responsePretty = computed(() =>
  exchange.value ? prettyJSON(exchange.value.responseBody) : "",
);

async function connect() {
  connecting.value = true;
  exchange.value = null;
  try {
    session.value = await openSession({
      baseUrl: baseUrl.value,
      username: username.value,
      password: password.value,
      insecureSkipVerify: insecure.value,
      auth: auth.value,
    });
    path.value = "/redfish/v1";
    message.success("已连接");
  } catch (e) {
    session.value = null;
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    connecting.value = false;
  }
}

async function disconnect() {
  if (!session.value) return;
  try {
    await closeSession(session.value.id);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    session.value = null;
    exchange.value = null;
  }
}

async function send() {
  if (!session.value) {
    message.warning("请先连接 BMC");
    return;
  }
  sending.value = true;
  try {
    exchange.value = await debugRequest(session.value.id, {
      method: method.value,
      path: path.value,
      body: body.value,
    });
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    sending.value = false;
  }
}

onMounted(async () => {
  try {
    const sessions = await listSessions();
    if (sessions.length > 0) {
      session.value = sessions[0];
      baseUrl.value = sessions[0].baseUrl;
      username.value = sessions[0].username;
      auth.value = sessions[0].auth || "basic";
      insecure.value = sessions[0].insecureSkipVerify;
    }
  } catch {
    // ignore when API is down
  }
});
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon">API</div>
      <div>
        <h1>Redfish 调试</h1>
        <p>连接 BMC 并发送原始 Redfish 请求，查看完整请求/响应</p>
      </div>
    </div>
    <div class="page-body">
      <div class="redfish-layout">
        <Card title="连接" size="small">
          <div style="display: flex; flex-direction: column; gap: 10px">
            <div>
              <div class="muted-text" style="margin-bottom: 4px">BMC 地址</div>
              <Input v-model:value="baseUrl" :disabled="!!session" placeholder="https://bmc-ip" />
            </div>
            <div>
              <div class="muted-text" style="margin-bottom: 4px">用户名</div>
              <Input v-model:value="username" :disabled="!!session" />
            </div>
            <div>
              <div class="muted-text" style="margin-bottom: 4px">密码</div>
              <Input.Password v-model:value="password" :disabled="!!session" />
            </div>
            <div>
              <div class="muted-text" style="margin-bottom: 4px">认证方式</div>
              <Select
                v-model:value="auth"
                style="width: 100%"
                :disabled="!!session"
                :options="[
                  { value: 'basic', label: 'Basic' },
                  { value: 'session', label: 'Session' },
                ]"
              />
            </div>
            <Checkbox v-model:checked="insecure" :disabled="!!session">
              忽略 TLS 证书错误
            </Checkbox>
            <Space>
              <Button type="primary" :loading="connecting" :disabled="!!session" @click="connect">
                连接
              </Button>
              <Button danger :disabled="!session" @click="disconnect">断开</Button>
            </Space>
            <div v-if="session" class="muted-text" style="font-size: 12px; line-height: 1.6">
              <div>会话：{{ session.id }}</div>
              <div>目标：{{ session.baseUrl }}</div>
              <div v-if="rootSummary">Root：{{ rootSummary }}</div>
            </div>
          </div>
        </Card>

        <Card title="请求" size="small">
          <Space wrap style="margin-bottom: 10px; width: 100%">
            <Select
              v-model:value="method"
              style="width: 110px"
              :options="['GET', 'POST', 'PATCH', 'PUT', 'DELETE'].map((v) => ({ value: v, label: v }))"
            />
            <Input v-model:value="path" class="mono" style="width: 360px" placeholder="/redfish/v1" />
            <Button type="primary" :loading="sending" :disabled="!session" @click="send">发送</Button>
          </Space>
          <div style="margin-bottom: 10px">
            <div class="muted-text" style="margin-bottom: 4px">Body（可选）</div>
            <Input.TextArea v-model:value="body" class="mono" :rows="4" placeholder='{"ResetType":"GracefulRestart"}' />
          </div>
          <div v-if="exchange" style="margin-bottom: 10px">
            <Tag :color="exchange.statusCode >= 200 && exchange.statusCode < 300 ? 'success' : 'error'">
              {{ exchange.status || exchange.statusCode || "ERR" }}
            </Tag>
            <Tag>{{ exchange.durationMs }} ms</Tag>
            <span class="mono muted-text">{{ exchange.url }}</span>
          </div>
          <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 12px">
            <div>
              <div class="muted-text" style="margin-bottom: 6px">响应 Headers</div>
              <pre class="pre-box mono">{{
                exchange
                  ? Object.entries(exchange.responseHeaders || {})
                      .map(([k, v]) => `${k}: ${v}`)
                      .join("\n")
                  : "发送请求后显示"
              }}</pre>
            </div>
            <div>
              <div class="muted-text" style="margin-bottom: 6px">响应 Body</div>
              <pre class="pre-box mono">{{ responsePretty || "发送请求后显示" }}</pre>
            </div>
          </div>
        </Card>
      </div>
    </div>
  </div>
</template>
