<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Alert,
  Button,
  Card,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "ant-design-vue";
import { ToolOutlined } from "@ant-design/icons-vue";
import {
  chassisControl,
  fetchChassis,
  fetchDevice,
  fetchSel,
  fetchSensors,
  type ChassisStatus,
  type IpmiDevice,
  type PowerAction,
  type SelEntry,
  type SelInfo,
  type SensorReading,
} from "../api/ipmi";
import { useIpmiSession } from "../composables/useIpmiSession";

const {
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
} = useIpmiSession();

const activeTab = ref<"power" | "sensors" | "sel" | "device">("power");
const chassis = ref<ChassisStatus | null>(null);
const device = ref<IpmiDevice | null>(null);
const sensors = ref<SensorReading[]>([]);
const selInfo = ref<SelInfo | null>(null);
const selEntries = ref<SelEntry[]>([]);
const loadingChassis = ref(false);
const loadingSensors = ref(false);
const loadingSel = ref(false);
const loadingDevice = ref(false);
const powerBusy = ref(false);

const powerActions: { action: PowerAction; label: string; danger?: boolean; confirm?: string }[] = [
  { action: "on", label: "开机" },
  { action: "off", label: "强制关机", danger: true, confirm: "将强制切断主机电源，确认继续？" },
  { action: "cycle", label: "电源循环", danger: true, confirm: "将断电后再上电，确认继续？" },
  { action: "reset", label: "硬复位", danger: true, confirm: "将硬复位主机，确认继续？" },
  { action: "soft", label: "软关机" },
];

async function onConnect() {
  chassis.value = null;
  device.value = null;
  sensors.value = [];
  selInfo.value = null;
  selEntries.value = [];
  try {
    await connect();
    device.value = session.value?.device ?? null;
    void loadChassis({ silent: true });
  } catch {
    // connect already toasted
  }
}

async function onDisconnect() {
  await disconnect();
  chassis.value = null;
  device.value = null;
  sensors.value = [];
  selInfo.value = null;
  selEntries.value = [];
}

async function loadChassis(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingChassis.value = true;
  try {
    chassis.value = await fetchChassis(session.value.id);
  } catch (e) {
    chassis.value = null;
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingChassis.value = false;
  }
}

async function loadSensors(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingSensors.value = true;
  try {
    sensors.value = await fetchSensors(session.value.id);
    if (!opts.silent) message.success(`已读取 ${sensors.value.length} 个传感器`);
  } catch (e) {
    sensors.value = [];
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingSensors.value = false;
  }
}

async function loadSel(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingSel.value = true;
  try {
    const data = await fetchSel(session.value.id);
    selInfo.value = data.info ?? null;
    selEntries.value = data.entries ?? [];
    if (!opts.silent) message.success(`已读取 ${selEntries.value.length} 条 SEL`);
  } catch (e) {
    selInfo.value = null;
    selEntries.value = [];
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingSel.value = false;
  }
}

async function loadDevice(opts: { silent?: boolean } = {}) {
  if (!session.value) {
    if (!opts.silent) message.warning("请先连接 BMC");
    return;
  }
  loadingDevice.value = true;
  try {
    device.value = await fetchDevice(session.value.id);
  } catch (e) {
    if (!opts.silent) message.error(e instanceof Error ? e.message : String(e));
  } finally {
    loadingDevice.value = false;
  }
}

function runPower(action: PowerAction, confirmText?: string) {
  if (!session.value) {
    message.warning("请先连接 BMC");
    return;
  }
  const doRun = async () => {
    powerBusy.value = true;
    try {
      const res = await chassisControl(session.value!.id, action);
      if (res.chassis) chassis.value = res.chassis;
      else await loadChassis({ silent: true });
      message.success(`已发送：${action}`);
    } catch (e) {
      message.error(e instanceof Error ? e.message : String(e));
    } finally {
      powerBusy.value = false;
    }
  };
  if (confirmText) {
    Modal.confirm({
      title: "确认电源操作",
      content: confirmText,
      okType: "danger",
      onOk: doRun,
    });
    return;
  }
  void doRun();
}

function selectTab(tab: typeof activeTab.value) {
  activeTab.value = tab;
  if (!session.value) return;
  if (tab === "power") void loadChassis({ silent: true });
  if (tab === "sensors" && sensors.value.length === 0) void loadSensors({ silent: true });
  if (tab === "sel" && selEntries.value.length === 0) void loadSel({ silent: true });
  if (tab === "device") void loadDevice({ silent: true });
}

function formatValue(row: SensorReading) {
  if (row.notPresent) return "不存在";
  if (!row.readingAvailable) return "无读数";
  if (row.hasAnalogReading && row.value != null) {
    return `${Number(row.value).toFixed(3)} ${row.unit || ""}`.trim();
  }
  if (row.raw != null) return `0x${row.raw.toString(16).padStart(2, "0")}`;
  return "-";
}

function thresholdColor(status?: string) {
  if (!status || status === "ok") return "success";
  if (status === "lnc" || status === "unc") return "warning";
  return "error";
}

function severityColor(sev?: string) {
  const s = (sev || "").toLowerCase();
  if (s.includes("critical") || s.includes("non-fatal")) return "error";
  if (s.includes("warning") || s.includes("degraded")) return "warning";
  if (s.includes("ok") || s.includes("info")) return "success";
  return "default";
}

const sensorColumns = [
  { title: "#", dataIndex: "number", key: "number", width: 56 },
  { title: "名称", dataIndex: "name", key: "name", ellipsis: true },
  { title: "类型", dataIndex: "type", key: "type", width: 120, ellipsis: true },
  { title: "读数", key: "reading", width: 140 },
  { title: "状态", dataIndex: "thresholdStatus", key: "thresholdStatus", width: 80 },
];

const selColumns = [
  { title: "ID", dataIndex: "recordId", key: "recordId", width: 70 },
  { title: "时间", dataIndex: "timestamp", key: "timestamp", width: 170 },
  { title: "传感器", key: "sensor", width: 140, ellipsis: true },
  { title: "描述", dataIndex: "description", key: "description", ellipsis: true },
  { title: "方向", dataIndex: "eventDir", key: "eventDir", width: 100 },
  { title: "级别", dataIndex: "severity", key: "severity", width: 90 },
];

const faultFlags = computed(() => {
  const c = chassis.value;
  if (!c) return [] as string[];
  const flags: string[] = [];
  if (c.powerFault) flags.push("电源故障");
  if (c.powerControlFault) flags.push("电源控制故障");
  if (c.powerOverload) flags.push("过载");
  if (c.acFailed) flags.push("AC 掉电");
  if (c.coolingFanFault) flags.push("风扇故障");
  if (c.driveFault) flags.push("驱动器故障");
  if (c.chassisIntrusionActive) flags.push("机箱入侵");
  if (c.interLock) flags.push("互锁");
  if (c.frontPanelLockout) flags.push("前面板锁定");
  return flags;
});

onMounted(async () => {
  await hydrate();
  if (session.value) {
    device.value = session.value.device ?? null;
    void loadChassis({ silent: true });
  }
});
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon"><ToolOutlined /></div>
      <div class="ipmi-head-main">
        <h1>IPMI 工具</h1>
        <p>标准 IPMI 能力：电源控制、传感器读数、SEL 事件日志（跨厂商通用部分）</p>
      </div>
    </div>

    <div class="page-body ipmi-page-body">
      <div class="ipmi-layout">
        <Card title="连接" size="small" class="ipmi-side">
          <div class="ipmi-form">
            <div>
              <div class="muted-text field-label">BMC 主机</div>
              <Input v-model:value="host" :disabled="!!session" placeholder="192.168.1.100" />
            </div>
            <div>
              <div class="muted-text field-label">端口</div>
              <InputNumber
                v-model:value="port"
                :disabled="!!session"
                :min="1"
                :max="65535"
                style="width: 100%"
              />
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
              <div class="muted-text field-label">接口</div>
              <Select
                v-model:value="iface"
                style="width: 100%"
                :disabled="!!session"
                :options="[
                  { value: 'lanplus', label: 'lanplus（IPMI 2.0，推荐）' },
                  { value: 'lan', label: 'lan（IPMI 1.5）' },
                ]"
              />
            </div>
            <Space>
              <Button type="primary" :loading="connecting" :disabled="!!session" @click="onConnect">
                连接
              </Button>
              <Button danger :disabled="!session" @click="onDisconnect">断开</Button>
            </Space>
            <div v-if="session" class="muted-text session-meta">
              <div>会话：{{ session.id }}</div>
              <div>目标：{{ session.address }}</div>
              <div v-if="deviceSummary">设备：{{ deviceSummary }}</div>
            </div>
            <div class="muted-text tip">
              默认 UDP 623。仅覆盖标准命令，不含厂商 OEM 扩展。
            </div>
          </div>
        </Card>

        <div class="ipmi-main">
          <div class="ipmi-tabs">
            <button
              v-for="t in [
                { key: 'power', label: '电源' },
                { key: 'sensors', label: '传感器' },
                { key: 'sel', label: 'SEL' },
                { key: 'device', label: '设备信息' },
              ]"
              :key="t.key"
              type="button"
              class="ipmi-tab"
              :class="{ active: activeTab === t.key }"
              @click="selectTab(t.key as typeof activeTab)"
            >
              {{ t.label }}
            </button>
          </div>

          <Card v-if="activeTab === 'power'" title="机箱电源" size="small">
            <template #extra>
              <Button size="small" :loading="loadingChassis" :disabled="!session" @click="loadChassis()">
                刷新状态
              </Button>
            </template>
            <div v-if="!session" class="muted-text">连接后可查看电源状态并执行标准 Chassis Control</div>
            <template v-else>
              <div class="power-status">
                <Tag :color="chassis?.powerIsOn ? 'success' : 'default'" style="font-size: 14px">
                  {{ chassis?.powerState || (loadingChassis ? "读取中…" : "未知") }}
                </Tag>
                <span v-if="chassis?.powerRestorePolicy" class="muted-text">
                  通电策略：{{ chassis.powerRestorePolicy }}
                </span>
              </div>
              <Alert
                v-if="faultFlags.length"
                type="warning"
                show-icon
                style="margin: 10px 0"
                :message="faultFlags.join('；')"
              />
              <Space wrap style="margin-top: 12px">
                <Button
                  v-for="a in powerActions"
                  :key="a.action"
                  :danger="a.danger"
                  :loading="powerBusy"
                  :disabled="!session"
                  @click="runPower(a.action, a.confirm)"
                >
                  {{ a.label }}
                </Button>
              </Space>
            </template>
          </Card>

          <Card v-else-if="activeTab === 'sensors'" title="传感器" size="small">
            <template #extra>
              <Button size="small" :loading="loadingSensors" :disabled="!session" @click="loadSensors()">
                刷新
              </Button>
            </template>
            <div v-if="!session" class="muted-text">连接后读取 SDR / Sensor Reading</div>
            <Table
              v-else
              size="small"
              :loading="loadingSensors"
              :columns="sensorColumns"
              :data-source="sensors"
              :pagination="{ pageSize: 20, showSizeChanger: true }"
              :row-key="(r: SensorReading) => `${r.number}-${r.name}`"
              :scroll="{ x: 640 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'reading'">
                  <span class="mono">{{ formatValue(record as SensorReading) }}</span>
                </template>
                <template v-else-if="column.key === 'thresholdStatus'">
                  <Tag
                    v-if="(record as SensorReading).thresholdStatus"
                    :color="thresholdColor((record as SensorReading).thresholdStatus)"
                  >
                    {{ (record as SensorReading).thresholdStatus }}
                  </Tag>
                  <span v-else class="muted-text">-</span>
                </template>
              </template>
            </Table>
          </Card>

          <Card v-else-if="activeTab === 'sel'" title="系统事件日志 (SEL)" size="small">
            <template #extra>
              <Button size="small" :loading="loadingSel" :disabled="!session" @click="loadSel()">
                刷新
              </Button>
            </template>
            <div v-if="!session" class="muted-text">连接后读取 SEL 条目</div>
            <template v-else>
              <div v-if="selInfo" class="sel-meta muted-text">
                版本 {{ selInfo.version || "-" }} · 条目 {{ selInfo.entries ?? selEntries.length }} ·
                剩余 {{ selInfo.freeBytes ?? "-" }} 字节
                <span v-if="selInfo.overflow"> · 已溢出</span>
              </div>
              <Table
                size="small"
                :loading="loadingSel"
                :columns="selColumns"
                :data-source="selEntries"
                :pagination="{ pageSize: 20, showSizeChanger: true }"
                :row-key="(r: SelEntry) => r.recordId"
                :scroll="{ x: 800 }"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'recordId'">
                    <span class="mono">0x{{ (record as SelEntry).recordId.toString(16).padStart(4, "0") }}</span>
                  </template>
                  <template v-else-if="column.key === 'timestamp'">
                    <span class="mono">
                      {{
                        (record as SelEntry).timestamp
                          ? new Date((record as SelEntry).timestamp!).toLocaleString()
                          : "-"
                      }}
                    </span>
                  </template>
                  <template v-else-if="column.key === 'sensor'">
                    <span>
                      {{
                        (record as SelEntry).sensorName ||
                        (record as SelEntry).sensorType ||
                        "-"
                      }}
                      <span
                        v-if="(record as SelEntry).sensorNumber != null"
                        class="muted-text mono"
                      >
                        (#{{ (record as SelEntry).sensorNumber }})
                      </span>
                    </span>
                  </template>
                  <template v-else-if="column.key === 'severity'">
                    <Tag :color="severityColor((record as SelEntry).severity)">
                      {{ (record as SelEntry).severity || "-" }}
                    </Tag>
                  </template>
                </template>
              </Table>
            </template>
          </Card>

          <Card v-else title="BMC 设备信息" size="small">
            <template #extra>
              <Button size="small" :loading="loadingDevice" :disabled="!session" @click="loadDevice()">
                刷新
              </Button>
            </template>
            <div v-if="!session" class="muted-text">连接后显示 Get Device ID</div>
            <div v-else-if="device" class="device-grid">
              <div class="overview-row" v-for="[k, v] in [
                ['Device ID', device.deviceId],
                ['固件版本', device.firmwareVersion],
                ['IPMI 版本', device.ipmiVersion],
                ['Manufacturer ID', device.manufacturerId],
                ['Product ID', device.productId],
                ['设备可用', device.deviceAvailable ? '是' : '否'],
                ['Chassis', device.supportChassis ? '支持' : '否'],
                ['Sensor', device.supportSensor ? '支持' : '否'],
                ['SEL', device.supportSel ? '支持' : '否'],
                ['SDR', device.supportSdrRepo ? '支持' : '否'],
                ['FRU', device.supportFru ? '支持' : '否'],
              ]" :key="String(k)">
                <span class="muted-text">{{ k }}</span>
                <span class="mono">{{ v ?? "-" }}</span>
              </div>
            </div>
          </Card>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ipmi-head-main {
  min-width: 0;
  flex: 1;
}

.ipmi-page-body {
  padding-top: 12px !important;
}

.ipmi-layout {
  display: grid;
  grid-template-columns: 280px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}

.ipmi-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.field-label {
  margin-bottom: 4px;
  font-size: 12px;
}

.session-meta {
  font-size: 12px;
  line-height: 1.6;
}

.tip {
  font-size: 12px;
  line-height: 1.5;
}

.ipmi-main {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.ipmi-tabs {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.ipmi-tab {
  border: 1px solid var(--bm-border);
  background: #fff;
  color: var(--bm-text);
  font: inherit;
  padding: 6px 12px;
  cursor: pointer;
  border-radius: var(--bm-radius);
}

.ipmi-tab.active {
  border-color: var(--bm-primary);
  background: var(--bm-primary-soft);
  color: var(--bm-primary);
  font-weight: 600;
}

.power-status {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.sel-meta {
  margin-bottom: 10px;
  font-size: 12px;
}

.device-grid {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.overview-row {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr);
  gap: 8px;
  align-items: baseline;
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  word-break: break-all;
}

@media (max-width: 900px) {
  .ipmi-layout {
    grid-template-columns: 1fr;
  }
}
</style>
