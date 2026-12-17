<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import {
  Button,
  Dropdown,
  Input,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "ant-design-vue";
import {
  AppstoreOutlined,
  CheckCircleOutlined,
  CloudServerOutlined,
  DesktopOutlined,
  DownOutlined,
  PlusOutlined,
  PoweroffOutlined,
  ReloadOutlined,
  SettingOutlined,
  UnorderedListOutlined,
} from "@ant-design/icons-vue";
import VSplit from "../components/VSplit.vue";
import { mockDevices } from "../data/devices";
import type { Device } from "../types";

const devices = ref<Device[]>([...mockDevices]);
const selectedRowKeys = ref<string[]>(["1"]);
const selectedId = ref("1");
const detailTab = ref("info");
const vendor = ref<string>();
const status = ref<string>();
const keyword = ref("");
const bottomH = ref(260);
const tableWrap = ref<HTMLElement | null>(null);
const tableScrollY = ref(200);

const MIN_TOP = 200;
const MIN_BOTTOM = 180;

const selected = computed(
  () => devices.value.find((d) => d.id === selectedId.value) || null,
);

const filtered = computed(() =>
  devices.value.filter((d) => {
    if (vendor.value && d.vendor !== vendor.value) return false;
    if (status.value && d.status !== status.value) return false;
    if (keyword.value) {
      const q = keyword.value.toLowerCase();
      const hay = `${d.hostname} ${d.bmcIp} ${d.model} ${d.note || ""}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  }),
);

const columns = [
  { title: "状态", dataIndex: "status", key: "status", width: 100 },
  { title: "主机名 / 备注", key: "hostname", width: 160 },
  { title: "BMC IP", dataIndex: "bmcIp", key: "bmcIp", width: 140 },
  { title: "厂商", dataIndex: "vendor", key: "vendor", width: 90 },
  { title: "型号", dataIndex: "model", key: "model", width: 180 },
  { title: "BMC 版本", dataIndex: "bmcVersion", key: "bmcVersion", width: 120 },
  { title: "电源", dataIndex: "power", key: "power", width: 100 },
  { title: "健康", dataIndex: "health", key: "health", width: 100 },
  { title: "最后在线", dataIndex: "lastOnline", key: "lastOnline", width: 170 },
];

const detailTabs = [
  { key: "info", label: "设备详情" },
  { key: "hardware", label: "硬件信息" },
  { key: "sensors", label: "传感器" },
  { key: "logs", label: "日志" },
  { key: "console", label: "控制台" },
];

const statusLabel: Record<string, string> = {
  online: "在线",
  offline: "离线",
  unknown: "未知",
};
const powerLabel: Record<string, string> = {
  on: "开机",
  off: "关机",
  unknown: "未知",
};
const healthLabel: Record<string, string> = {
  ok: "正常",
  warning: "告警",
  critical: "严重",
  unknown: "未知",
};

function onRowClick(record: Device) {
  selectedId.value = record.id;
  selectedRowKeys.value = [record.id];
}

function todo(name: string) {
  message.info(`${name}（开发中）`);
}

function onSelectChange(keys: (string | number)[]) {
  selectedRowKeys.value = keys.map(String);
  if (keys.length) selectedId.value = String(keys[keys.length - 1]);
}

function customRow(record: Device) {
  return {
    onClick: () => onRowClick(record),
    style: {
      cursor: "pointer",
      background: record.id === selectedId.value ? "#e6f4ff" : undefined,
    },
  };
}

const discoverMenu = {
  items: [
    { key: "scan", label: "网段扫描", onClick: () => todo("网段扫描") },
    {
      key: "ssdp",
      label: "被动监听 / SSDP",
      onClick: () =>
        message.info("请打开侧栏「网络与部署 → 设备发现」使用被动监听"),
    },
  ],
};

function measureTable() {
  const el = tableWrap.value;
  if (!el) return;
  // leave room for table header (~39px)
  tableScrollY.value = Math.max(80, el.clientHeight - 42);
}

function onSplitUpdate(h: number) {
  bottomH.value = h;
  nextTick(measureTable);
}

onMounted(() => {
  measureTable();
  window.addEventListener("resize", measureTable);
});

onBeforeUnmount(() => {
  window.removeEventListener("resize", measureTable);
});
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon"><DesktopOutlined /></div>
      <div>
        <h1>设备管理</h1>
        <p>管理已发现与手动添加的 BMC 设备，支持批量操作与详情查看</p>
      </div>
    </div>

    <div class="page-body page-body-fill">
      <VSplit
        v-model="bottomH"
        :min-top="MIN_TOP"
        :min-bottom="MIN_BOTTOM"
        storage-key="bmctool.devices.split.bottom"
        @update:model-value="onSplitUpdate"
      >
        <template #top>
          <div class="devices-top">
            <div class="devices-toolbar">
              <div class="toolbar-row">
                <Dropdown :menu="discoverMenu">
                  <Button type="primary">
                    发现设备
                    <DownOutlined />
                  </Button>
                </Dropdown>
                <Button @click="todo('添加设备')"><PlusOutlined /> 添加设备</Button>
                <Button @click="todo('导入')">导入</Button>
                <Button @click="todo('导出')">导出</Button>
                <Button @click="todo('批量操作')">批量操作</Button>
              </div>
              <div class="toolbar-row">
                <Select
                  v-model:value="vendor"
                  allow-clear
                  placeholder="全部厂商"
                  style="width: 140px"
                  :options="[
                    { value: 'Dell', label: 'Dell' },
                    { value: 'HPE', label: 'HPE' },
                    { value: 'Lenovo', label: 'Lenovo' },
                    { value: 'Huawei', label: 'Huawei' },
                  ]"
                />
                <Select
                  v-model:value="status"
                  allow-clear
                  placeholder="全部状态"
                  style="width: 140px"
                  :options="[
                    { value: 'online', label: '在线' },
                    { value: 'offline', label: '离线' },
                    { value: 'unknown', label: '未知' },
                  ]"
                />
                <Input.Search
                  v-model:value="keyword"
                  class="grow"
                  placeholder="搜索主机名 / IP / 型号 / 备注"
                  allow-clear
                />
                <Space>
                  <Button type="text" @click="todo('刷新')"><ReloadOutlined /></Button>
                  <Button type="text" @click="todo('列设置')"><SettingOutlined /></Button>
                  <Button type="text"><UnorderedListOutlined /></Button>
                  <Button type="text"><AppstoreOutlined /></Button>
                </Space>
              </div>
            </div>

            <div ref="tableWrap" class="devices-table-wrap">
              <Table
                size="small"
                :columns="columns"
                :data-source="filtered"
                :pagination="false"
                row-key="id"
                :row-selection="{ selectedRowKeys, onChange: onSelectChange }"
                :custom-row="customRow"
                :scroll="{ y: tableScrollY, x: 1100 }"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'status'">
                    <span class="status-dot" :class="record.status" />
                    {{ statusLabel[record.status] }}
                  </template>
                  <template v-else-if="column.key === 'hostname'">
                    <div>{{ record.hostname }}</div>
                    <div class="muted-text" style="font-size: 12px">{{ record.note || "-" }}</div>
                  </template>
                  <template v-else-if="column.key === 'bmcIp'">
                    <span class="link-ip">{{ record.bmcIp }}</span>
                  </template>
                  <template v-else-if="column.key === 'power'">
                    <PoweroffOutlined />
                    {{ powerLabel[record.power] }}
                  </template>
                  <template v-else-if="column.key === 'health'">
                    <span
                      :class="
                        record.health === 'ok'
                          ? 'ok-text'
                          : record.health === 'warning'
                            ? 'warn-text'
                            : 'muted-text'
                      "
                    >
                      <CheckCircleOutlined v-if="record.health === 'ok'" />
                      {{ healthLabel[record.health] }}
                    </span>
                  </template>
                </template>
              </Table>
            </div>
          </div>
        </template>

        <template #bottom>
          <div class="detail-panel">
            <div class="detail-nav">
              <button
                v-for="t in detailTabs"
                :key="t.key"
                :class="{ active: detailTab === t.key }"
                @click="detailTab = t.key"
              >
                {{ t.label }}
              </button>
            </div>
            <div v-if="selected && detailTab === 'info'" class="detail-main">
              <div class="detail-top">
                <div class="detail-title">
                  <h2>{{ selected.hostname }}</h2>
                  <span class="ip">{{ selected.bmcIp }}</span>
                  <Tag :color="selected.status === 'online' ? 'success' : 'default'">
                    {{ statusLabel[selected.status] }}
                  </Tag>
                </div>
                <Space wrap>
                  <Button size="small" @click="todo('电源')">电源</Button>
                  <Button size="small" @click="todo('控制台')">控制台</Button>
                  <Button size="small" @click="todo('打开 Web')">打开 Web</Button>
                  <Button size="small" @click="todo('编辑')">编辑</Button>
                  <Button size="small">...</Button>
                </Space>
              </div>
              <div class="detail-grid">
                <div class="server-art">
                  <div>
                    <div class="bay" />
                    <div class="bay" />
                    <div class="bay" />
                    <div class="bay" />
                  </div>
                  <CloudServerOutlined style="font-size: 28px; color: #64748b; align-self: center" />
                </div>
                <div class="kv">
                  <div class="k">厂商</div><div class="v">{{ selected.vendor }}</div>
                  <div class="k">型号</div><div class="v">{{ selected.model }}</div>
                  <div class="k">序列号</div><div class="v">{{ selected.serial || "-" }}</div>
                  <div class="k">BMC 版本</div><div class="v">{{ selected.bmcVersion }}</div>
                  <div class="k">Redfish</div>
                  <div v-if="selected.redfish" class="v ok-text"><CheckCircleOutlined /> 支持</div>
                  <div v-else class="v muted-text">不支持</div>
                  <div class="k">IPMI</div>
                  <div v-if="selected.ipmi" class="v ok-text"><CheckCircleOutlined /> 支持</div>
                  <div v-else class="v muted-text">不支持</div>
                </div>
                <div class="kv">
                  <div class="k">主机名</div><div class="v">{{ selected.hostname }}</div>
                  <div class="k">MAC</div><div class="v">{{ selected.mac || "-" }}</div>
                  <div class="k">健康</div>
                  <div class="v" :class="selected.health === 'ok' ? 'ok-text' : 'warn-text'">
                    {{ healthLabel[selected.health] }}
                  </div>
                  <div class="k">电源</div><div class="v">{{ powerLabel[selected.power] }}</div>
                  <div class="k">运行时间</div><div class="v">{{ selected.uptime || "-" }}</div>
                  <div class="k">最后在线</div><div class="v">{{ selected.lastOnline }}</div>
                </div>
              </div>
            </div>
            <div v-else-if="selected" class="detail-main">
              <div class="placeholder-card">
                「{{ detailTabs.find((t) => t.key === detailTab)?.label }}」内容将随后续能力接入。
              </div>
            </div>
            <div v-else class="detail-main">
              <div class="placeholder-card">请选择一台设备查看详情</div>
            </div>
          </div>
        </template>
      </VSplit>
    </div>
  </div>
</template>
