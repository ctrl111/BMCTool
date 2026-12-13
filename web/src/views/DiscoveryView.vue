<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import {
  Alert,
  Button,
  Card,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "ant-design-vue";
import {
  ClearOutlined,
  CopyOutlined,
  GlobalOutlined,
  PlayCircleOutlined,
  PoweroffOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons-vue";
import {
  clearHits,
  getDiscoveryStatus,
  listDiscoveryNics,
  startListen,
  stopListen,
  type DiscoveryHit,
  type DiscoveryLog,
  type NicInfo,
} from "../api/discovery";
import { openExternalUrl } from "../api/dhcp";

const nics = ref<NicInfo[]>([]);
const nicsLoading = ref(false);
const ifaceName = ref("");
const listening = ref(false);
const dhcpListening = ref(false);
const busy = ref(false);
const hits = ref<DiscoveryHit[]>([]);
const logs = ref<DiscoveryLog[]>([]);
const warning = ref("");
const logBoxRef = ref<HTMLElement | null>(null);
let timer: number | undefined;
let nicTimer: number | undefined;

const nicOptions = computed(() =>
  nics.value.map((n) => {
    const title =
      n.displayName && n.displayName !== n.name
        ? `${n.name} · ${n.displayName}`
        : n.name;
    const ip = n.ipv4s?.length ? ` (${n.ipv4s.join(", ")})` : "";
    const st = n.up ? "" : " [Down]";
    return { value: n.name, label: `${title}${ip}${st}` };
  }),
);

const hitColumns = [
  { title: "IP", dataIndex: "ip", key: "ip", width: 140 },
  { title: "推断网段", dataIndex: "cidr", key: "cidr", width: 140 },
  { title: "MAC", dataIndex: "mac", key: "mac", width: 160 },
  { title: "来源", dataIndex: "source", key: "source", width: 90 },
  { title: "主机名 / 备注", key: "note", ellipsis: true },
  { title: "最近发现", dataIndex: "lastSeen", key: "lastSeen", width: 100 },
  { title: "操作", key: "actions", width: 160 },
];

const sourceColor: Record<string, string> = {
  dhcp: "blue",
  ssdp: "purple",
  arp: "cyan",
};

function applyStatus(s: Awaited<ReturnType<typeof getDiscoveryStatus>>) {
  listening.value = s.listening;
  dhcpListening.value = s.dhcpListening;
  hits.value = s.hits || [];
  logs.value = s.logs || [];
  warning.value = s.warning || "";
  if (s.interfaceName && !ifaceName.value) {
    ifaceName.value = s.interfaceName;
  }
}

async function loadNics(silent = false) {
  if (!silent) nicsLoading.value = true;
  try {
    nics.value = await listDiscoveryNics();
    if (!ifaceName.value) {
      const up = nics.value.find((n) => n.up) || nics.value[0];
      if (up) ifaceName.value = up.name;
    }
  } catch (e) {
    if (!silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    nicsLoading.value = false;
  }
}

async function refresh() {
  try {
    applyStatus(await getDiscoveryStatus());
  } catch {
    // ignore poll errors
  }
}

async function onToggle() {
  if (!ifaceName.value) {
    message.warning("请先选择网卡");
    return;
  }
  busy.value = true;
  const wasListening = listening.value;
  try {
    const s = wasListening
      ? await stopListen()
      : await startListen(ifaceName.value);
    applyStatus(s);
    if (s.warning) {
      message.warning(s.warning);
    } else {
      message.success(wasListening ? "监听已停止" : "监听已启动");
    }
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
    await refresh();
  } finally {
    busy.value = false;
  }
}

async function onClearHits() {
  busy.value = true;
  try {
    applyStatus(await clearHits());
    message.success("已清空发现结果");
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    busy.value = false;
  }
}

async function copyText(text: string) {
  const v = (text || "").trim();
  if (!v) {
    message.warning("没有可复制的内容");
    return;
  }
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(v);
    } else {
      const ta = document.createElement("textarea");
      ta.value = v;
      ta.style.position = "fixed";
      ta.style.left = "-9999px";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      document.body.removeChild(ta);
    }
    message.success(`已复制 ${v}`);
  } catch (e) {
    message.error(e instanceof Error ? e.message : "复制失败");
  }
}

async function openWeb(ip: string) {
  const host = (ip || "").trim();
  if (!host) return;
  const url = `https://${host}`;
  try {
    await openExternalUrl(url);
  } catch {
    window.open(url, "_blank", "noopener,noreferrer");
  }
}

function fmtTime(t: string) {
  try {
    return new Date(t).toLocaleTimeString();
  } catch {
    return t;
  }
}

function scrollLogsToBottom() {
  nextTick(() => {
    const el = logBoxRef.value;
    if (el) el.scrollTop = el.scrollHeight;
  });
}

watch(
  () => logs.value.length,
  () => scrollLogsToBottom(),
);

onMounted(async () => {
  await loadNics();
  await refresh();
  timer = window.setInterval(() => refresh(), 1500);
  nicTimer = window.setInterval(() => loadNics(true), 8000);
});

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
  if (nicTimer) window.clearInterval(nicTimer);
});
</script>

<template>
  <div class="page discovery-page">
    <div class="page-head discovery-head">
      <div class="page-head-icon"><SearchOutlined /></div>
      <div class="discovery-head-main">
        <div class="discovery-title-row">
          <h1>设备发现</h1>
          <Tag :color="listening ? 'success' : 'default'">
            {{ listening ? "监听中" : "已停止" }}
          </Tag>
          <Tag v-if="listening && dhcpListening" color="blue">DHCP</Tag>
          <Tag v-if="listening" color="purple">SSDP</Tag>
          <Tag v-if="listening" color="cyan">ARP</Tag>
        </div>
        <p>直连 BMC 管理口，被动监听 DHCP / SSDP / ARP，推断固定 IP 与网段（无需 Npcap）</p>
      </div>
      <div class="discovery-head-actions">
        <Button type="primary" :danger="listening" :loading="busy" @click="onToggle">
          <template #icon>
            <PoweroffOutlined v-if="listening" />
            <PlayCircleOutlined v-else />
          </template>
          {{ listening ? "停止监听" : "开始监听" }}
        </Button>
      </div>
    </div>

    <div class="page-body discovery-body">
      <Alert
        type="info"
        show-icon
        style="margin-bottom: 12px"
        message="操作步骤"
        description="1) 笔记本网线直连 BMC 管理口  2) 选择该网卡并开始监听  3) 复位或重新上电 BMC  4) 在结果中查看 IP / 网段。完全静默的静态 BMC 可能无报文；若 DHCP 监听失败请先停止本工具的 DHCP 服务。"
      />

      <Alert
        v-if="warning"
        type="warning"
        show-icon
        closable
        style="margin-bottom: 12px"
        :message="warning"
      />

      <div class="discovery-grid">
        <Card size="small" title="网卡" class="discovery-card">
          <div class="form-grid">
            <label>监听网卡</label>
            <div class="nic-row">
              <Select
                v-model:value="ifaceName"
                :options="nicOptions"
                :loading="nicsLoading"
                :disabled="listening"
                show-search
                option-filter-prop="label"
                placeholder="选择接管理口的网卡"
                style="flex: 1; min-width: 0"
              />
              <Button
                :loading="nicsLoading"
                :disabled="listening"
                title="刷新网卡"
                @click="loadNics()"
              >
                <template #icon><ReloadOutlined /></template>
              </Button>
            </div>
          </div>
          <div class="muted-text tip">
            建议断开 Wi‑Fi，仅保留接管理口的有线网卡。发现 IP 后，请将本机改到同一网段再访问 BMC。
          </div>
        </Card>

        <Card size="small" title="说明" class="discovery-card">
          <ul class="hint-list">
            <li><b>dhcp</b>：BMC 发出的 Discover/Request（含 Requested IP）</li>
            <li><b>ssdp</b>：Redfish SSDP 公告或 M-SEARCH 响应</li>
            <li><b>arp</b>：本机邻居/ARP 表中该网卡上的条目</li>
          </ul>
          <div class="muted-text">
            无掩码时按 /24 推断网段。本功能不做完整抓包，不依赖 Npcap。
          </div>
        </Card>
      </div>

      <Card size="small" class="discovery-card" style="margin-top: 12px">
        <template #title>
          发现结果
          <Tag style="margin-left: 8px">{{ hits.length }}</Tag>
        </template>
        <template #extra>
          <Button size="small" :disabled="!hits.length" :loading="busy" @click="onClearHits">
            <template #icon><ClearOutlined /></template>
            清空
          </Button>
        </template>
        <Table
          size="small"
          :columns="hitColumns"
          :data-source="hits"
          :pagination="false"
          :row-key="(r: DiscoveryHit) => `${r.source}-${r.ip}-${r.mac || ''}-${r.firstSeen}`"
          :locale="{ emptyText: listening ? '监听中，等待 BMC 报文…' : '暂无结果，请开始监听' }"
          :scroll="{ y: 260, x: 900 }"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'ip'">
              <button class="ip-copy" type="button" @click="copyText(record.ip)">
                {{ record.ip }}
                <CopyOutlined class="ip-copy-icon" />
              </button>
            </template>
            <template v-else-if="column.key === 'source'">
              <Tag :color="sourceColor[record.source] || 'default'">{{ record.source }}</Tag>
            </template>
            <template v-else-if="column.key === 'note'">
              <div>{{ record.hostname || "-" }}</div>
              <div class="muted-text" style="font-size: 12px">{{ record.note || "" }}</div>
            </template>
            <template v-else-if="column.key === 'lastSeen'">
              {{ fmtTime(record.lastSeen) }}
            </template>
            <template v-else-if="column.key === 'actions'">
              <Space>
                <Button size="small" type="link" @click="copyText(record.ip)">复制</Button>
                <Button size="small" type="link" @click="openWeb(record.ip)">
                  <GlobalOutlined /> Web
                </Button>
              </Space>
            </template>
          </template>
        </Table>
      </Card>

      <Card size="small" title="监听日志" class="discovery-card" style="margin-top: 12px">
        <div ref="logBoxRef" class="log-box">
          <div v-for="(l, i) in logs" :key="i" class="log-line">
            <span class="log-time">{{ fmtTime(l.time) }}</span>
            <span :class="['log-level', l.level]">{{ l.level }}</span>
            <span>{{ l.message }}</span>
          </div>
          <div v-if="!logs.length" class="muted-text">暂无日志</div>
        </div>
      </Card>
    </div>
  </div>
</template>

<style scoped>
.discovery-head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 16px 10px;
  border-bottom: 1px solid #f0f0f0;
}

.discovery-head-main {
  flex: 1;
  min-width: 0;
}

.discovery-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.discovery-title-row h1 {
  margin: 0;
  font-size: 18px;
}

.discovery-head p {
  margin: 4px 0 0;
  color: #6b7280;
  font-size: 13px;
}

.discovery-head-actions {
  margin-left: auto;
}

.discovery-body {
  padding: 12px 16px 16px !important;
  overflow: auto !important;
}

.discovery-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.discovery-card :deep(.ant-card-head) {
  min-height: 38px;
  padding: 0 12px;
  font-weight: 600;
}

.discovery-card :deep(.ant-card-body) {
  padding: 12px;
}

.form-grid {
  display: grid;
  grid-template-columns: 88px 1fr;
  gap: 8px 10px;
  align-items: center;
}

.form-grid label {
  color: #6b7280;
}

.nic-row {
  display: flex;
  gap: 6px;
  align-items: center;
  min-width: 0;
}

.tip {
  margin-top: 10px;
  line-height: 1.5;
}

.hint-list {
  margin: 0 0 8px;
  padding-left: 18px;
  line-height: 1.7;
}

.muted-text {
  color: #6b7280;
}

.log-box {
  height: 200px;
  overflow: auto;
  background: #0f172a;
  color: #e2e8f0;
  border-radius: 4px;
  padding: 10px 12px;
  font-family: Consolas, "Cascadia Code", monospace;
  font-size: 12px;
  line-height: 1.55;
}

.log-line {
  display: grid;
  grid-template-columns: 72px 56px 1fr;
  gap: 8px;
}

.log-time {
  color: #94a3b8;
}

.log-level.info {
  color: #38bdf8;
}
.log-level.warn {
  color: #fbbf24;
}
.log-level.error {
  color: #f87171;
}

.ip-copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0;
  border: 0;
  background: transparent;
  color: #1677ff;
  cursor: pointer;
  font: inherit;
}

.ip-copy:hover {
  text-decoration: underline;
}

.ip-copy-icon {
  font-size: 12px;
  opacity: 0.75;
}

@media (max-width: 1100px) {
  .discovery-grid {
    grid-template-columns: 1fr;
  }
}
</style>
