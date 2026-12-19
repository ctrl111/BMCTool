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
  Table,
  Tag,
  message,
} from "ant-design-vue";
import { DatabaseOutlined } from "@ant-design/icons-vue";
import {
  fetchInventory,
  fetchOverview,
  normalizeODataPath,
  type Inventory,
  type Overview,
} from "../api";
import { useRedfishSession } from "../composables/useRedfishSession";
import { goToPage } from "../navigation";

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

const overview = ref<Overview | null>(null);
const inventory = ref<Inventory | null>(null);
const loadingOverview = ref(false);
const loadingInventory = ref(false);

async function onConnect() {
  overview.value = null;
  inventory.value = null;
  try {
    await connect();
    void loadOverview({ silent: true });
    void loadInventory({ silent: true });
  } catch {
    // connect already toasted
  }
}

async function onDisconnect() {
  await disconnect();
  overview.value = null;
  inventory.value = null;
}

async function loadOverview(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingOverview.value = true;
  try {
    overview.value = await fetchOverview(session.value.id);
  } catch (e) {
    overview.value = null;
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingOverview.value = false;
  }
}

async function loadInventory(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingInventory.value = true;
  try {
    inventory.value = await fetchInventory(session.value.id);
    if (opts.silent) return;
    const n =
      (inventory.value.processors?.length || 0) +
      (inventory.value.memoryModules?.length || 0) +
      (inventory.value.drives?.length || 0) +
      (inventory.value.pcieDevices?.length || 0);
    if (n === 0) {
      message.warning("未读到硬件条目（电源关闭时部分 BMC 不暴露明细）");
    } else {
      message.success(`硬件配置已更新（${n} 项）`);
    }
  } catch (e) {
    inventory.value = null;
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingInventory.value = false;
  }
}

function formatMiB(mib?: number) {
  if (!mib || mib <= 0) return "-";
  if (mib >= 1024) {
    const gib = mib / 1024;
    return Number.isInteger(gib) ? `${gib} GiB` : `${gib.toFixed(1)} GiB`;
  }
  return `${mib} MiB`;
}

function formatBytes(bytes?: number) {
  if (!bytes || bytes <= 0) return "-";
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let n = bytes;
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i += 1;
  }
  return `${n < 10 && i > 0 ? n.toFixed(1) : Math.round(n)} ${units[i]}`;
}

function kv(rows: Array<[string, string | undefined]>) {
  return rows.filter(([, v]) => !!v);
}

function openInRedfish(p?: string) {
  if (!p) return;
  // Prefer normalized path for the debug page quick navigation via hash query isn't available;
  // open Redfish and user can paste. Store last path on sessionStorage for RedfishView.
  sessionStorage.setItem("bmctool.redfish.path", normalizeODataPath(p));
  goToPage("redfish");
}

function isGpuLike(record: {
  deviceClass?: string;
  deviceType?: string;
  name?: string;
  model?: string;
  manufacturer?: string;
}) {
  const blob = [
    record.deviceClass,
    record.deviceType,
    record.name,
    record.model,
    record.manufacturer,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
  return /gpu|nvidia|amd|display|processing.?accelerator|vga|a100|h100|l40|rtx|instinct/.test(blob);
}

const processorColumns = [
  { title: "插槽", dataIndex: "socket", key: "socket", width: 90 },
  { title: "厂商", dataIndex: "manufacturer", key: "manufacturer", width: 100 },
  { title: "型号", dataIndex: "model", key: "model" },
  { title: "SN", dataIndex: "serialNumber", key: "serialNumber", width: 140 },
  { title: "核心", key: "cores", width: 90 },
  { title: "类型", dataIndex: "processorType", key: "processorType", width: 80 },
  { title: "健康", dataIndex: "statusHealth", key: "statusHealth", width: 70 },
];

const memoryColumns = [
  { title: "位置", dataIndex: "deviceLocator", key: "deviceLocator", width: 120 },
  { title: "厂商", dataIndex: "manufacturer", key: "manufacturer", width: 100 },
  { title: "型号/PN", key: "modelPn" },
  { title: "SN", dataIndex: "serialNumber", key: "serialNumber", width: 140 },
  { title: "容量", key: "capacity", width: 90 },
  { title: "类型", dataIndex: "memoryDeviceType", key: "memoryDeviceType", width: 80 },
  { title: "频率", key: "speed", width: 90 },
];

const driveColumns = [
  { title: "名称", dataIndex: "name", key: "name", width: 120 },
  { title: "厂商", dataIndex: "manufacturer", key: "manufacturer", width: 100 },
  { title: "型号", dataIndex: "model", key: "model" },
  { title: "SN", dataIndex: "serialNumber", key: "serialNumber", width: 140 },
  { title: "容量", key: "capacity", width: 100 },
  { title: "介质", dataIndex: "mediaType", key: "mediaType", width: 70 },
  { title: "协议", dataIndex: "protocol", key: "protocol", width: 70 },
];

const pcieColumns = [
  { title: "名称", dataIndex: "name", key: "name", width: 140 },
  { title: "厂商", dataIndex: "manufacturer", key: "manufacturer", width: 100 },
  { title: "型号", dataIndex: "model", key: "model" },
  { title: "SN", dataIndex: "serialNumber", key: "serialNumber", width: 140 },
  { title: "类别", dataIndex: "deviceClass", key: "deviceClass", width: 140 },
  { title: "固件", dataIndex: "firmwareVersion", key: "firmwareVersion", width: 100 },
];

const nicColumns = [
  { title: "名称", dataIndex: "name", key: "name", width: 140 },
  { title: "厂商", dataIndex: "manufacturer", key: "manufacturer", width: 100 },
  { title: "型号", dataIndex: "model", key: "model" },
  { title: "SN", dataIndex: "serialNumber", key: "serialNumber", width: 140 },
  { title: "MAC", dataIndex: "macAddress", key: "macAddress", width: 140 },
];

const inventorySummary = computed(() => {
  const inv = inventory.value;
  if (!inv) return "";
  const parts: string[] = [];
  if (inv.processors?.length) parts.push(`CPU ${inv.processors.length}`);
  if (inv.memorySummary?.totalMiB) parts.push(`内存 ${formatMiB(inv.memorySummary.totalMiB)}`);
  else if (inv.memoryModules?.length) parts.push(`内存条 ${inv.memoryModules.length}`);
  if (inv.drives?.length) parts.push(`硬盘 ${inv.drives.length}`);
  if (inv.pcieDevices?.length) parts.push(`PCIe ${inv.pcieDevices.length}`);
  if (inv.networkAdapters?.length) parts.push(`网卡 ${inv.networkAdapters.length}`);
  return parts.join(" · ");
});

onMounted(async () => {
  await hydrate();
  if (session.value) {
    void loadOverview({ silent: true });
    void loadInventory({ silent: true });
  }
});
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon"><DatabaseOutlined /></div>
      <div class="inv-head-main">
        <h1>硬件信息</h1>
        <p>通过 Redfish 采集 CPU / 内存 / 硬盘 / PCIe 等资产（型号、SN）</p>
      </div>
      <div class="inv-head-actions">
        <Button size="small" @click="goToPage('redfish')">打开 Redfish 调试</Button>
      </div>
    </div>

    <div class="page-body inv-page-body">
      <div class="inv-layout">
        <Card title="连接" size="small" class="inv-side">
          <div class="inv-form">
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
            <Checkbox v-model:checked="insecure" :disabled="!!session">忽略 TLS 证书错误</Checkbox>
            <Space>
              <Button type="primary" :loading="connecting" :disabled="!!session" @click="onConnect">
                连接
              </Button>
              <Button danger :disabled="!session" @click="onDisconnect">断开</Button>
            </Space>
            <div v-if="session" class="muted-text session-meta">
              <div>目标：{{ session.baseUrl }}</div>
              <div v-if="rootSummary">Root：{{ rootSummary }}</div>
            </div>
          </div>
        </Card>

        <Card title="系统概览" size="small" class="inv-overview">
          <template #extra>
            <Button
              size="small"
              :loading="loadingOverview"
              :disabled="!session"
              @click="loadOverview()"
            >
              刷新概览
            </Button>
          </template>
          <div v-if="!session" class="muted-text">连接后可读取电源、型号、序列号等摘要</div>
          <div v-else-if="!overview && !loadingOverview" class="muted-text">点击「刷新概览」拉取摘要</div>
          <template v-else-if="overview">
            <Alert
              v-if="overview.warnings?.length"
              type="warning"
              show-icon
              style="margin-bottom: 10px"
              :message="overview.warnings.join('；')"
            />
            <div class="overview-grid">
              <div class="overview-block">
                <div class="overview-title">服务</div>
                <div
                  v-for="[k, v] in kv([
                    ['厂商', overview.vendor],
                    ['产品', overview.product],
                    ['版本', overview.redfishVersion],
                    ['UUID', overview.uuid],
                  ])"
                  :key="'root-' + k"
                  class="overview-row"
                >
                  <span class="muted-text">{{ k }}</span>
                  <span class="mono">{{ v }}</span>
                </div>
              </div>
              <div v-if="overview.system" class="overview-block">
                <div class="overview-title">
                  System
                  <a
                    v-if="overview.system.path"
                    class="overview-link"
                    href="#"
                    @click.prevent="openInRedfish(overview.system.path)"
                  >调试</a>
                </div>
                <div
                  v-for="[k, v] in kv([
                    ['电源', overview.system.powerState],
                    ['健康', overview.system.statusHealth],
                    ['厂商', overview.system.manufacturer],
                    ['型号', overview.system.model],
                    ['序列号', overview.system.serialNumber],
                    ['BIOS', overview.system.biosVersion],
                  ])"
                  :key="'sys-' + k"
                  class="overview-row"
                >
                  <span class="muted-text">{{ k }}</span>
                  <span class="mono">{{ v }}</span>
                </div>
              </div>
              <div v-if="overview.chassis" class="overview-block">
                <div class="overview-title">
                  Chassis
                  <a
                    v-if="overview.chassis.path"
                    class="overview-link"
                    href="#"
                    @click.prevent="openInRedfish(overview.chassis.path)"
                  >调试</a>
                </div>
                <div
                  v-for="[k, v] in kv([
                    ['类型', overview.chassis.chassisType],
                    ['健康', overview.chassis.statusHealth],
                    ['厂商', overview.chassis.manufacturer],
                    ['型号', overview.chassis.model],
                    ['序列号', overview.chassis.serialNumber],
                  ])"
                  :key="'ch-' + k"
                  class="overview-row"
                >
                  <span class="muted-text">{{ k }}</span>
                  <span class="mono">{{ v }}</span>
                </div>
              </div>
              <div v-if="overview.manager" class="overview-block">
                <div class="overview-title">
                  Manager
                  <a
                    v-if="overview.manager.path"
                    class="overview-link"
                    href="#"
                    @click.prevent="openInRedfish(overview.manager.path)"
                  >调试</a>
                </div>
                <div
                  v-for="[k, v] in kv([
                    ['类型', overview.manager.managerType],
                    ['固件', overview.manager.firmwareVersion],
                    ['型号', overview.manager.model],
                    ['健康', overview.manager.statusHealth],
                    ['IPv4', overview.manager.ipv4],
                    ['MAC', overview.manager.macAddress],
                  ])"
                  :key="'mgr-' + k"
                  class="overview-row"
                >
                  <span class="muted-text">{{ k }}</span>
                  <span class="mono">{{ v }}</span>
                </div>
              </div>
            </div>
          </template>
        </Card>
      </div>

      <Card title="硬件配置" size="small">
        <template #extra>
          <Space :size="8">
            <span v-if="inventorySummary" class="muted-text inventory-summary">{{ inventorySummary }}</span>
            <Button
              type="primary"
              size="small"
              :loading="loadingInventory"
              :disabled="!session"
              @click="loadInventory()"
            >
              读取硬件配置
            </Button>
          </Space>
        </template>

        <div v-if="!session" class="muted-text">连接 BMC 后可读取 CPU / 内存 / 硬盘 / PCIe 等明细</div>
        <div v-else-if="!inventory && !loadingInventory" class="muted-text">
          点击「读取硬件配置」拉取清单；电源关闭时部分 BMC 可能只返回空集合
        </div>
        <template v-else-if="inventory">
          <Alert
            v-if="inventory.warnings?.length"
            type="warning"
            show-icon
            style="margin-bottom: 10px"
            :message="inventory.warnings.join('；')"
          />

          <div class="inv-section">
            <div class="inv-title">
              CPU / 处理器
              <a
                v-if="inventory.systemPath"
                class="overview-link"
                href="#"
                @click.prevent="openInRedfish(inventory.systemPath.replace(/\/?$/, '') + '/Processors')"
              >调试集合</a>
            </div>
            <Table
              size="small"
              :columns="processorColumns"
              :data-source="inventory.processors || []"
              :pagination="false"
              row-key="path"
              :locale="{ emptyText: '无处理器数据' }"
              :scroll="{ x: 720 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'cores'">
                  {{ record.totalCores || "-" }}{{ record.totalThreads ? ` / ${record.totalThreads}T` : "" }}
                </template>
                <template v-else-if="column.key === 'model'">
                  <a
                    v-if="record.path"
                    href="#"
                    class="overview-link"
                    @click.prevent="openInRedfish(record.path)"
                  >{{ record.model || record.name || "-" }}</a>
                  <span v-else>{{ record.model || record.name || "-" }}</span>
                </template>
              </template>
            </Table>
          </div>

          <div class="inv-section">
            <div class="inv-title">
              内存
              <span v-if="inventory.memorySummary?.totalMiB" class="inv-badge">
                合计 {{ formatMiB(inventory.memorySummary.totalMiB) }}
                · {{ inventory.memorySummary.moduleCount }} 条
              </span>
            </div>
            <Table
              size="small"
              :columns="memoryColumns"
              :data-source="inventory.memoryModules || []"
              :pagination="false"
              row-key="path"
              :locale="{ emptyText: '无内存条数据' }"
              :scroll="{ x: 780, y: 220 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'modelPn'">
                  {{ record.partNumber || record.model || "-" }}
                </template>
                <template v-else-if="column.key === 'capacity'">
                  {{ formatMiB(record.capacityMiB) }}
                </template>
                <template v-else-if="column.key === 'speed'">
                  {{ record.operatingSpeedMhz ? `${record.operatingSpeedMhz} MHz` : "-" }}
                </template>
              </template>
            </Table>
          </div>

          <div class="inv-section">
            <div class="inv-title">
              硬盘 / 存储
              <span v-if="inventory.drives?.length" class="inv-badge">{{ inventory.drives.length }} 块</span>
            </div>
            <Table
              size="small"
              :columns="driveColumns"
              :data-source="inventory.drives || []"
              :pagination="false"
              row-key="path"
              :locale="{ emptyText: '无硬盘数据（仅使用 Storage/Drives；不从 PCIe 回填）' }"
              :scroll="{ x: 780 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'capacity'">
                  {{ formatBytes(record.capacityBytes) }}
                </template>
                <template v-else-if="column.key === 'model'">
                  <a
                    v-if="record.path"
                    href="#"
                    class="overview-link"
                    @click.prevent="openInRedfish(record.path)"
                  >{{ record.model || "-" }}</a>
                  <span v-else>{{ record.model || "-" }}</span>
                </template>
              </template>
            </Table>
          </div>

          <div class="inv-section">
            <div class="inv-title">PCIe 设备（含显卡）</div>
            <Table
              size="small"
              :columns="pcieColumns"
              :data-source="inventory.pcieDevices || []"
              :pagination="false"
              row-key="path"
              :locale="{ emptyText: '无 PCIe 数据' }"
              :scroll="{ x: 800 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'model'">
                  <a
                    v-if="record.path"
                    href="#"
                    class="overview-link"
                    @click.prevent="openInRedfish(record.path)"
                  >{{ record.model || "-" }}</a>
                  <span v-else>{{ record.model || "-" }}</span>
                </template>
                <template v-else-if="column.key === 'deviceClass'">
                  <Tag v-if="isGpuLike(record)" color="purple">GPU</Tag>
                  {{ record.deviceClass || record.deviceType || "-" }}
                </template>
              </template>
            </Table>
          </div>

          <div v-if="inventory.networkAdapters?.length" class="inv-section">
            <div class="inv-title">网卡</div>
            <Table
              size="small"
              :columns="nicColumns"
              :data-source="inventory.networkAdapters"
              :pagination="false"
              row-key="path"
              :scroll="{ x: 720 }"
            />
          </div>
        </template>
      </Card>
    </div>
  </div>
</template>

<style scoped>
.inv-head-main {
  flex: 1;
  min-width: 0;
}

.inv-head-actions {
  margin-left: auto;
}

.inv-page-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: auto !important;
}

.inv-layout {
  display: grid;
  grid-template-columns: 300px 1fr;
  gap: 8px;
  align-items: start;
}

.inv-form {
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

.overview-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.overview-block {
  min-width: 0;
}

.overview-title {
  font-weight: 600;
  font-size: 13px;
  margin-bottom: 6px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.overview-link {
  font-weight: 400;
  font-size: 12px;
}

.overview-row {
  display: grid;
  grid-template-columns: 64px 1fr;
  gap: 8px;
  font-size: 12px;
  line-height: 1.6;
  word-break: break-all;
}

.inventory-summary {
  font-size: 12px;
}

.inv-section {
  margin-bottom: 14px;
}

.inv-title {
  font-weight: 600;
  font-size: 13px;
  margin-bottom: 6px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.inv-badge {
  font-weight: 400;
  font-size: 12px;
  color: #6b7280;
}

@media (max-width: 1100px) {
  .inv-layout,
  .overview-grid {
    grid-template-columns: 1fr;
  }
}
</style>
