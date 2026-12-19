<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import {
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
import {
  ClearOutlined,
  CloudServerOutlined,
  CopyOutlined,
  DeleteOutlined,
  GlobalOutlined,
  PlayCircleOutlined,
  PoweroffOutlined,
  ReloadOutlined,
} from "@ant-design/icons-vue";
import {
  applyDhcp,
  clearDhcpLogs,
  deleteLease,
  deleteReservation,
  getDhcpStatus,
  listNics,
  openExternalUrl,
  pingTarget,
  saveDhcpConfig,
  scanPool,
  startDhcp,
  stopDhcp,
  upsertReservation,
  type DhcpConfig,
  type Lease,
  type LogEntry,
  type NicInfo,
  type PingResult,
  type Reservation,
} from "../api/dhcp";

const nics = ref<NicInfo[]>([]);
const nicsLoading = ref(false);
const running = ref(false);
const busy = ref(false);
const leases = ref<Lease[]>([]);
const selectedLeaseKeys = ref<string[]>([]);
const reservations = ref<Reservation[]>([]);
const logs = ref<LogEntry[]>([]);
const logBoxRef = ref<HTMLElement | null>(null);
const reserveForm = reactive({ mac: "", ip: "", note: "" });
const pingTargetIp = ref("192.168.100.101");
const pingRes = ref<PingResult | null>(null);
const pinging = ref(false);
let timer: number | undefined;

const cfg = reactive<DhcpConfig>({
  interfaceName: "",
  ipv4: "192.168.100.1",
  subnetMask: "255.255.255.0",
  gateway: "",
  autoStart: true,
  poolStart: "192.168.100.2",
  poolEnd: "192.168.100.254",
  leaseHours: 24,
  dns: "",
  ipv4Only: true,
  enableReserve: false,
  systemLog: false,
});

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

/** Prefer a non-link-local address when filling the form. */
function pickAddress(n: NicInfo | undefined): { ip: string; mask: string } | null {
  if (!n?.addresses?.length && !n?.ipv4s?.length) return null;
  const addrs = n.addresses?.length
    ? n.addresses
    : (n.ipv4s || []).map((ip) => ({ ip, mask: "255.255.255.0", cidr: ip }));
  const preferred =
    addrs.find((a) => !a.ip.startsWith("169.254.")) || addrs[0];
  if (!preferred) return null;
  return { ip: preferred.ip, mask: preferred.mask || "255.255.255.0" };
}

function ipToUint(ip: string): number | null {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(ip.trim());
  if (!m) return null;
  const parts = [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])];
  if (parts.some((p) => p > 255)) return null;
  return (((parts[0] << 24) >>> 0) + (parts[1] << 16) + (parts[2] << 8) + parts[3]) >>> 0;
}

function uintToIp(v: number): string {
  return `${(v >>> 24) & 255}.${(v >>> 16) & 255}.${(v >>> 8) & 255}.${v & 255}`;
}

/** Suggest a DHCP pool in the same subnet as the host IP (excludes host / network / broadcast). */
function suggestPool(ipv4: string, mask: string): { start: string; end: string } | null {
  const host = ipToUint(ipv4);
  const m = ipToUint(mask || "255.255.255.0");
  if (host == null || m == null) return null;
  const network = (host & m) >>> 0;
  const broadcast = (network | (~m >>> 0)) >>> 0;
  const first = (network + 1) >>> 0;
  const last = (broadcast - 1) >>> 0;
  if (last < first) return null;

  // Match reference DHCP tool: pool = 本机IP+1 .. last usable (.254 on /24).
  let start = (host + 1) >>> 0;
  if (start < first || start > last) {
    start = first === host ? ((first + 1) >>> 0) : first;
  }
  if (start > last || start === host) return null;
  let end = last;
  if (end === host) end = (end - 1) >>> 0;
  if (end < start) return null;
  return { start: uintToIp(start), end: uintToIp(end) };
}

function sameSubnet(ipA: string, ipB: string, mask: string): boolean {
  const a = ipToUint(ipA);
  const b = ipToUint(ipB);
  const m = ipToUint(mask || "255.255.255.0");
  if (a == null || b == null || m == null) return false;
  return ((a & m) >>> 0) === ((b & m) >>> 0);
}

function poolMatchesLocalIp(): boolean {
  return (
    sameSubnet(cfg.ipv4, cfg.poolStart, cfg.subnetMask) &&
    sameSubnet(cfg.ipv4, cfg.poolEnd, cfg.subnetMask)
  );
}

/** Full usable host range in the subnet (typically .1–.254 on /24). */
function fullSubnetPool(ipv4: string, mask: string): { start: string; end: string } | null {
  const host = ipToUint(ipv4);
  const m = ipToUint(mask || "255.255.255.0");
  if (host == null || m == null) return null;
  const network = (host & m) >>> 0;
  const broadcast = (network | (~m >>> 0)) >>> 0;
  const first = (network + 1) >>> 0;
  const last = (broadcast - 1) >>> 0;
  if (last < first) return null;
  return { start: uintToIp(first), end: uintToIp(last) };
}

/** Align address pool with current local IPv4/mask. */
function syncPoolFromLocalIp(force = true) {
  if (!force && poolMatchesLocalIp()) return true;
  const pool = suggestPool(cfg.ipv4, cfg.subnetMask);
  if (!pool) return false;
  cfg.poolStart = pool.start;
  cfg.poolEnd = pool.end;
  pingTargetIp.value = pool.start;
  return true;
}

function fillFromNic(name: string) {
  const n = nics.value.find((x) => x.name === name);
  const addr = pickAddress(n);
  if (!addr) return;
  cfg.ipv4 = addr.ip;
  cfg.subnetMask = addr.mask;
  syncPoolFromLocalIp(true);
}

function onNicChange(name: string) {
  cfg.interfaceName = name;
  fillFromNic(name);
}

const leaseColumns = [
  { title: "IP", dataIndex: "ip", key: "ip", width: 160 },
  { title: "MAC", dataIndex: "mac", key: "mac", width: 170 },
  { title: "主机名", dataIndex: "hostname", key: "hostname" },
  { title: "厂商", dataIndex: "vendor", key: "vendor", width: 120 },
  { title: "状态", dataIndex: "status", key: "status", width: 90 },
  { title: "操作", key: "actions", width: 200 },
];

async function copyLeaseIp(ip: string) {
  const text = (ip || "").trim();
  if (!text) {
    message.warning("没有可复制的 IP");
    return;
  }
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.left = "-9999px";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      document.body.removeChild(ta);
    }
    message.success(`已复制 ${text}`);
  } catch (e) {
    message.error(e instanceof Error ? e.message : "复制失败");
  }
}

function httpsUrlForIp(ip: string): string {
  const host = (ip || "").trim();
  if (!host) return "";
  if (/^https?:\/\//i.test(host)) return host;
  return `https://${host}`;
}

async function openLeaseWeb(ip: string) {
  const url = httpsUrlForIp(ip);
  if (!url) {
    message.warning("没有可打开的 IP");
    return;
  }
  try {
    await openExternalUrl(url);
  } catch {
    // Fallback when API unavailable (e.g. pure static preview).
    window.open(url, "_blank", "noopener,noreferrer");
  }
}

const leaseRowSelection = computed(() => ({
  selectedRowKeys: selectedLeaseKeys.value,
  onChange: (keys: (string | number)[]) => {
    selectedLeaseKeys.value = keys.map(String);
  },
  getCheckboxProps: (record: Lease) => ({
    disabled: !(record.mac || "").trim(),
  }),
}));

function pruneSelectedLeases() {
  const alive = new Set(leases.value.map((l) => (l.mac || "").trim()).filter(Boolean));
  selectedLeaseKeys.value = selectedLeaseKeys.value.filter((k) => alive.has(k));
}

async function onDeleteLease(record: Lease) {
  const mac = (record.mac || "").trim();
  const ip = (record.ip || "").trim();
  if (!mac) {
    message.warning("缺少 MAC，无法清除");
    return;
  }
  if (
    !window.confirm(
      `清除本机租约记录 ${ip || mac}？\n\n` +
        `这只删除工具里的记录，不会通知 BMC 释放 IP。\n` +
        `BMC 仍可能继续使用原地址；要重新申请，请拔插网线或重启 BMC。\n` +
        `若 BMC 其实还在线，也可点「扫描地址池」找回。`,
    )
  ) {
    return;
  }
  busy.value = true;
  try {
    const s = await deleteLease(mac);
    applyStatus(s, { syncConfig: false });
    selectedLeaseKeys.value = selectedLeaseKeys.value.filter((k) => k !== mac);
    message.success(`已清除 ${ip || mac}。重新上线请拔插网线，或扫描地址池`);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    busy.value = false;
  }
}

async function onBatchDeleteLeases() {
  const keys = selectedLeaseKeys.value.map((k) => k.trim()).filter(Boolean);
  if (!keys.length) {
    message.warning("请先勾选要清除的租约");
    return;
  }
  const label =
    keys.length <= 3
      ? keys
          .map((mac) => {
            const hit = leases.value.find((l) => (l.mac || "").trim() === mac);
            return hit?.ip || mac;
          })
          .join("、")
      : `${keys.length} 条`;
  if (
    !window.confirm(
      `一键清除已选 ${keys.length} 条租约记录（${label}）？\n\n` +
        `这只删除工具里的记录，不会通知 BMC 释放 IP。\n` +
        `BMC 仍可能继续使用原地址；要重新申请，请拔插网线或重启 BMC。\n` +
        `若 BMC 其实还在线，也可点「扫描地址池」找回。`,
    )
  ) {
    return;
  }
  busy.value = true;
  let ok = 0;
  let last: Awaited<ReturnType<typeof deleteLease>> | null = null;
  const errors: string[] = [];
  try {
    for (const mac of keys) {
      try {
        last = await deleteLease(mac);
        ok += 1;
      } catch (e) {
        errors.push(`${mac}: ${e instanceof Error ? e.message : String(e)}`);
      }
    }
    if (last) applyStatus(last, { syncConfig: false });
    else await refresh(false);
    selectedLeaseKeys.value = [];
    if (ok && !errors.length) {
      message.success(`已清除 ${ok} 条。重新上线请拔插网线，或扫描地址池`);
    } else if (ok) {
      message.warning(`已清除 ${ok} 条，失败 ${errors.length} 条`);
    } else {
      message.error(errors[0] || "清除失败");
    }
  } finally {
    busy.value = false;
  }
}

const scanning = ref(false);
async function onScanPool() {
  scanning.value = true;
  try {
    // Use form pool when valid; otherwise fall back to subnet .1–.254 before save.
    if (!poolMatchesLocalIp()) {
      const full = fullSubnetPool(cfg.ipv4, cfg.subnetMask);
      if (full) {
        cfg.poolStart = full.start;
        cfg.poolEnd = full.end;
      }
    }
    // Persist current form so backend scan matches what the user sees.
    const saved = await saveDhcpConfig({ ...cfg });
    applyStatus(saved, { syncConfig: true });
    const s = await scanPool();
    applyStatus(s, { syncConfig: false });
    const list = s.leases || [];
    const online = list.filter((l) => l.status === "在线" || l.status === "有效").length;
    const offline = list.filter((l) => l.status === "离线").length;
    message.success(
      list.length
        ? `扫描完成：共 ${list.length} 条（在线 ${online}，离线 ${offline}）`
        : "扫描完成，地址池内未发现在线设备",
    );
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    scanning.value = false;
  }
}

async function onToggleReserve() {
  try {
    const s = await saveDhcpConfig({ ...cfg });
    applyStatus(s, { syncConfig: true });
    message.success(cfg.enableReserve ? "已启用地址保留" : "已关闭地址保留");
  } catch (e) {
    cfg.enableReserve = !cfg.enableReserve;
    message.error(e instanceof Error ? e.message : String(e));
  }
}

function leaseStatusColor(status: string) {
  switch (status) {
    case "在线":
    case "有效":
      return "success";
    case "离线":
      return "default";
    case "提供中":
      return "processing";
    default:
      return "processing";
  }
}

function isReservedMac(mac: string) {
  const m = (mac || "").toLowerCase().replace(/-/g, ":");
  return reservations.value.some((r) => (r.mac || "").toLowerCase() === m);
}

async function onBindLease(record: Lease) {
  busy.value = true;
  try {
    if (!cfg.enableReserve) {
      cfg.enableReserve = true;
      await saveDhcpConfig({ ...cfg });
    }
    const s = await upsertReservation({ mac: record.mac, ip: record.ip, note: record.hostname || "" });
    applyStatus(s, { syncConfig: false });
    message.success(`已绑定 ${record.mac} → ${record.ip}`);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    busy.value = false;
  }
}

async function onAddReservation() {
  busy.value = true;
  try {
    if (!cfg.enableReserve) {
      cfg.enableReserve = true;
      await saveDhcpConfig({ ...cfg });
    }
    const s = await upsertReservation({
      mac: reserveForm.mac,
      ip: reserveForm.ip,
      note: reserveForm.note,
    });
    applyStatus(s, { syncConfig: false });
    reserveForm.mac = "";
    reserveForm.ip = "";
    reserveForm.note = "";
    message.success("地址保留已添加");
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    busy.value = false;
  }
}

async function onDeleteReservation(mac: string) {
  if (!window.confirm(`删除地址保留 ${mac}？`)) return;
  busy.value = true;
  try {
    const s = await deleteReservation(mac);
    applyStatus(s, { syncConfig: false });
    message.success("已删除地址保留");
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    busy.value = false;
  }
}

const reserveColumns = [
  { title: "MAC", dataIndex: "mac", key: "mac" },
  { title: "固定 IP", dataIndex: "ip", key: "ip", width: 140 },
  { title: "备注", dataIndex: "note", key: "note" },
  { title: "操作", key: "actions", width: 90 },
];

function applyStatus(
  s: Awaited<ReturnType<typeof getDhcpStatus>>,
  opts: { syncConfig?: boolean } = {},
) {
  running.value = s.running;
  // Polling must NOT overwrite local form fields, or the NIC select appears to "vanish".
  if (opts.syncConfig) {
    Object.assign(cfg, s.config);
    // Server may still have default 192.168.100.x pool — fix if it drifts from local IPv4.
    syncPoolFromLocalIp(false);
  }
  leases.value = s.leases || [];
  pruneSelectedLeases();
  reservations.value = s.reservations || [];
  // Keep chronological order: oldest at top, newest at bottom.
  logs.value = s.logs || [];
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

async function onClearLogs() {
  try {
    const s = await clearDhcpLogs();
    applyStatus(s);
    message.success("日志已清除");
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  }
}

async function refresh(syncConfig = false) {
  try {
    const s = await getDhcpStatus();
    applyStatus(s, { syncConfig });
  } catch {
    // ignore when API down
  }
}

async function loadNics(opts: { fillIp?: boolean; silent?: boolean } = {}) {
  const fillIp = !!opts.fillIp;
  if (!opts.silent) nicsLoading.value = true;
  try {
    nics.value = await listNics();
    if (!cfg.interfaceName && nics.value.length) {
      cfg.interfaceName = nics.value[0].name;
      fillFromNic(cfg.interfaceName);
      return;
    }
    // Selection disappeared (USB NIC unplugged, etc.)
    if (cfg.interfaceName && !nics.value.some((n) => n.name === cfg.interfaceName)) {
      cfg.interfaceName = nics.value[0]?.name || "";
      if (cfg.interfaceName) fillFromNic(cfg.interfaceName);
      return;
    }
    // Only overwrite IP/mask when explicitly requested (first load / after apply / manual refresh)
    if (fillIp && cfg.interfaceName) {
      fillFromNic(cfg.interfaceName);
    }
  } catch (e) {
    if (!opts.silent) {
      message.error(e instanceof Error ? e.message : String(e));
    }
  } finally {
    if (!opts.silent) nicsLoading.value = false;
  }
}

async function onRefreshNics() {
  await loadNics({ fillIp: true });
  message.success("网卡列表已刷新");
}

async function onApply() {
  busy.value = true;
  try {
    // Only rewrite pool when it drifted off the local subnet; keep user edits like .1–.254.
    syncPoolFromLocalIp(false);
    const s = await applyDhcp({ ...cfg });
    applyStatus(s, { syncConfig: true });
    await loadNics({ fillIp: true }); // refresh live addresses after apply
    message.success(cfg.autoStart ? "网卡已配置，DHCP 已启动" : "网卡 IP 已配置成功");
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    message.error({ content: msg, duration: 6 });
    await refresh(false);
    await loadNics({ fillIp: true });
  } finally {
    busy.value = false;
  }
}

async function onToggle() {
  busy.value = true;
  const wasRunning = running.value;
  try {
    const s = wasRunning ? await stopDhcp() : await startDhcp();
    applyStatus(s, { syncConfig: true });
    message.success(wasRunning ? "服务已停止" : "服务已启动");
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
    await refresh(false);
  } finally {
    busy.value = false;
  }
}

async function onPing() {
  if (!cfg.interfaceName) {
    message.warning("请先选择网卡");
    return;
  }
  const source = (cfg.ipv4 || "").trim();
  if (!source) {
    message.warning("请先填写本机 IPv4（Ping 将绑定该地址）");
    return;
  }
  pinging.value = true;
  pingRes.value = null;
  try {
    pingRes.value = await pingTarget(pingTargetIp.value, source);
  } catch (e) {
    message.error(e instanceof Error ? e.message : String(e));
  } finally {
    pinging.value = false;
  }
}

function fmtTime(t: string) {
  try {
    const d = new Date(t);
    return d.toLocaleTimeString();
  } catch {
    return t;
  }
}

let nicTimer: number | undefined;

onMounted(async () => {
  await loadNics({ fillIp: true });
  await refresh(true); // first load: sync config from server
  // refresh(true) may restore old pool defaults; keep pool on the same subnet as local IP.
  syncPoolFromLocalIp(false);
  timer = window.setInterval(() => refresh(false), 2000);
  // Soft background refresh of NIC list (no dropdown interrupt, no IP overwrite)
  nicTimer = window.setInterval(() => loadNics({ fillIp: false, silent: true }), 8000);
});

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
  if (nicTimer) window.clearInterval(nicTimer);
});
</script>

<template>
  <div class="page dhcp-page">
    <div class="page-head dhcp-head">
      <div class="page-head-icon"><CloudServerOutlined /></div>
      <div class="dhcp-head-main">
        <div class="dhcp-title-row">
          <h1>DHCP 服务</h1>
          <Tag :color="running ? 'success' : 'default'">{{ running ? "运行中" : "已停止" }}</Tag>
        </div>
        <p>为本机直连 BMC 网口分配地址，便于带外访问与调试</p>
      </div>
      <div class="dhcp-head-actions">
        <Button
          type="primary"
          :danger="running"
          :loading="busy"
          @click="onToggle"
        >
          <template #icon>
            <PoweroffOutlined v-if="running" />
            <PlayCircleOutlined v-else />
          </template>
          {{ running ? "停止服务" : "启动服务" }}
        </Button>
      </div>
    </div>

    <div class="page-body dhcp-body">
      <div class="dhcp-grid">
        <Card size="small" title="网卡与 IP 配置" class="dhcp-card">
          <div class="form-grid">
            <label>网卡</label>
            <div class="nic-row">
              <Select
                v-model:value="cfg.interfaceName"
                :options="nicOptions"
                :loading="nicsLoading"
                show-search
                option-filter-prop="label"
                placeholder="选择网卡"
                style="flex: 1; min-width: 0"
                @change="(v: string) => onNicChange(v)"
              />
              <Button
                :loading="nicsLoading"
                title="刷新网卡列表与当前 IP"
                @click="onRefreshNics"
              >
                <template #icon><ReloadOutlined /></template>
              </Button>
            </div>
            <label>本机 IPv4</label>
            <Input v-model:value="cfg.ipv4" @blur="() => syncPoolFromLocalIp(false)" />
            <label>子网掩码</label>
            <Input v-model:value="cfg.subnetMask" @blur="() => syncPoolFromLocalIp(false)" />
            <label>默认网关</label>
            <Input v-model:value="cfg.gateway" placeholder="可选" />
          </div>
          <div class="form-checks">
            <Checkbox v-model:checked="cfg.autoStart">配置后自动启用 DHCP 服务</Checkbox>
          </div>
          <Button type="primary" :loading="busy" style="margin-top: 10px" @click="onApply">
            应用网卡配置
          </Button>
        </Card>

        <Card size="small" title="DHCP 配置" class="dhcp-card">
          <div class="form-grid">
            <label>地址池起始</label>
            <Input v-model:value="cfg.poolStart" />
            <label>地址池结束</label>
            <Input v-model:value="cfg.poolEnd" />
            <label>租约时间</label>
            <Select
              v-model:value="cfg.leaseHours"
              style="width: 100%"
              :options="[
                { value: 1, label: '1 小时' },
                { value: 8, label: '8 小时' },
                { value: 24, label: '24 小时' },
                { value: 72, label: '72 小时' },
                { value: 168, label: '7 天' },
              ]"
            />
            <label>DNS</label>
            <Input v-model:value="cfg.dns" placeholder="可选" />
          </div>
          <div class="form-checks">
            <Checkbox v-model:checked="cfg.ipv4Only">仅分配 IPv4</Checkbox>
            <Checkbox v-model:checked="cfg.enableReserve" @change="onToggleReserve">
              启用地址保留（MAC 绑定）
            </Checkbox>
            <Checkbox v-model:checked="cfg.systemLog">记录到系统日志</Checkbox>
          </div>
          <div v-if="cfg.enableReserve" class="reserve-box">
            <div class="muted-text" style="margin-bottom: 8px">
              启用后：已绑定的 MAC 将永远只分配对应 IP；可从租约点「绑定」，或手动添加。
            </div>
            <Space wrap style="width: 100%; margin-bottom: 8px">
              <Input v-model:value="reserveForm.mac" placeholder="MAC 如 00:0c:29:a6:fe:d1" style="width: 200px" />
              <Input v-model:value="reserveForm.ip" placeholder="固定 IP" style="width: 140px" />
              <Input v-model:value="reserveForm.note" placeholder="备注（可选）" style="width: 120px" />
              <Button type="primary" size="small" :loading="busy" @click="onAddReservation">添加绑定</Button>
            </Space>
            <Table
              size="small"
              :columns="reserveColumns"
              :data-source="reservations"
              :pagination="false"
              row-key="mac"
              :locale="{ emptyText: '暂无绑定（可从租约「绑定」或上方手动添加）' }"
              :scroll="{ y: 120 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'actions'">
                  <Button size="small" type="link" danger :disabled="busy" @click="onDeleteReservation(record.mac)">
                    删除
                  </Button>
                </template>
              </template>
            </Table>
          </div>
        </Card>
      </div>

      <Card size="small" class="dhcp-card" style="margin-top: 12px">
        <template #title>租约列表</template>
        <template #extra>
          <Space :size="8">
            <Button
              size="small"
              danger
              :disabled="busy || !selectedLeaseKeys.length"
              :loading="busy && !!selectedLeaseKeys.length"
              @click="onBatchDeleteLeases"
              title="清除勾选的租约记录"
            >
              <template #icon><DeleteOutlined /></template>
              一键删除{{ selectedLeaseKeys.length ? ` (${selectedLeaseKeys.length})` : "" }}
            </Button>
            <Button size="small" :loading="scanning" @click="onScanPool" title="扫描在线设备并校验租约连通性">
              <template #icon><ReloadOutlined /></template>
              扫描/校验
            </Button>
          </Space>
        </template>
        <Table
          size="small"
          :columns="leaseColumns"
          :data-source="leases"
          :pagination="false"
          row-key="mac"
          :row-selection="leaseRowSelection"
          :locale="{ emptyText: '暂无租约。正常分配后会出现在此；清除记录后需拔插网线才会重新申请，或点「扫描地址池」找回在线 BMC' }"
          :scroll="{ y: 180 }"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'ip'">
              <button type="button" class="ip-copy" title="点击复制 IP" @click="copyLeaseIp(record.ip)">
                {{ record.ip }}
                <CopyOutlined class="ip-copy-icon" />
              </button>
            </template>
            <template v-else-if="column.key === 'status'">
              <Tag :color="leaseStatusColor(record.status)">{{ record.status }}</Tag>
            </template>
            <template v-else-if="column.key === 'actions'">
              <Space :size="4">
                <Button size="small" type="link" @click="openLeaseWeb(record.ip)">
                  <template #icon><GlobalOutlined /></template>
                  Web
                </Button>
                <Button
                  v-if="cfg.enableReserve && !isReservedMac(record.mac)"
                  size="small"
                  type="link"
                  :disabled="busy"
                  @click="onBindLease(record)"
                >
                  绑定
                </Button>
                <Tag v-else-if="cfg.enableReserve && isReservedMac(record.mac)" color="blue">已绑定</Tag>
                <Button size="small" type="link" danger :disabled="busy" @click="onDeleteLease(record)">
                  <template #icon><DeleteOutlined /></template>
                  清除记录
                </Button>
              </Space>
            </template>
          </template>
        </Table>
      </Card>

      <div class="dhcp-bottom">
        <Card size="small" title="服务日志（实时）" class="dhcp-card">
          <template #extra>
            <Button size="small" :disabled="!logs.length" @click="onClearLogs">
              <template #icon><ClearOutlined /></template>
              清除日志
            </Button>
          </template>
          <div ref="logBoxRef" class="log-box">
            <div v-for="(l, i) in logs" :key="i" class="log-line">
              <span class="log-time">{{ fmtTime(l.time) }}</span>
              <span :class="['log-level', l.level]">{{ l.level }}</span>
              <span>{{ l.message }}</span>
            </div>
            <div v-if="!logs.length" class="muted-text">暂无日志</div>
          </div>
        </Card>

        <Card size="small" title="连通性测试" class="dhcp-card">
          <div class="muted-text" style="margin-bottom: 8px">
            绑定选中网卡源地址：{{ cfg.ipv4 || "未设置" }}
            <span v-if="cfg.interfaceName">（{{ cfg.interfaceName }}）</span>
          </div>
          <Space wrap style="width: 100%; margin-bottom: 10px">
            <Input v-model:value="pingTargetIp" style="width: 200px" placeholder="目标 BMC / IP" />
            <Button type="primary" :loading="pinging" @click="onPing">Ping</Button>
          </Space>
          <div v-if="pingRes" class="ping-result" :class="{ ok: pingRes.ok, bad: !pingRes.ok }">
            {{ pingRes.summary }}
          </div>
          <pre v-if="pingRes?.raw" class="ping-raw">{{ pingRes.raw }}</pre>
        </Card>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dhcp-head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 16px 10px;
  border-bottom: 1px solid #f0f0f0;
}

.dhcp-head-main {
  flex: 1;
  min-width: 0;
}

.dhcp-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.dhcp-title-row h1 {
  margin: 0;
  font-size: 18px;
}

.dhcp-head p {
  margin: 4px 0 0;
  color: #6b7280;
  font-size: 13px;
}

.dhcp-head-actions {
  margin-left: auto;
}

.dhcp-body {
  padding: 12px 16px 16px !important;
  overflow: auto !important;
}

.dhcp-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.dhcp-card :deep(.ant-card-head) {
  min-height: 38px;
  padding: 0 12px;
  font-weight: 600;
}

.dhcp-card :deep(.ant-card-body) {
  padding: 12px;
}

.form-grid {
  display: grid;
  grid-template-columns: 88px 1fr;
  gap: 8px 10px;
  align-items: center;
}

.nic-row {
  display: flex;
  gap: 6px;
  align-items: center;
  min-width: 0;
}

.form-grid label {
  color: #6b7280;
  font-size: 13px;
}

.form-checks {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}

.dhcp-bottom {
  display: grid;
  grid-template-columns: 1.4fr 1fr;
  gap: 12px;
  margin-top: 12px;
}

.log-box {
  height: 220px;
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

.ping-result {
  padding: 10px 12px;
  border-radius: 4px;
  font-size: 13px;
  margin-bottom: 8px;
}
.ping-result.ok {
  background: #f6ffed;
  color: #389e0d;
  border: 1px solid #b7eb8f;
}
.ping-result.bad {
  background: #fff2f0;
  color: #cf1322;
  border: 1px solid #ffccc7;
}

.ping-raw {
  margin: 0;
  max-height: 160px;
  overflow: auto;
  background: #f8fafc;
  border: 1px solid #e5e7eb;
  border-radius: 4px;
  padding: 8px 10px;
  font-size: 12px;
  white-space: pre-wrap;
}

.reserve-box {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px dashed #e5e7eb;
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
  .dhcp-grid,
  .dhcp-bottom {
    grid-template-columns: 1fr;
  }
}
</style>
