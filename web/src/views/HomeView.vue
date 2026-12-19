<script setup lang="ts">
import { HomeOutlined } from "@ant-design/icons-vue";
import { mockDevices } from "../data/devices";

const online = mockDevices.filter((d) => d.status === "online").length;
const offline = mockDevices.filter((d) => d.status === "offline").length;
const pending = 2;

const stats = [
  { key: "total", label: "设备总数", value: mockDevices.length, color: "#1f2937" },
  { key: "online", label: "在线", value: online, color: "#389e0d" },
  { key: "offline", label: "离线", value: offline, color: "#4b5563" },
  { key: "inspect", label: "待巡检", value: pending, color: "#1677ff" },
];
</script>

<template>
  <div class="page home-page">
    <div class="page-head home-head">
      <div class="page-head-icon home-head-icon"><HomeOutlined /></div>
      <div>
        <h1>主页</h1>
        <p>总览当前资产与快捷入口</p>
      </div>
    </div>

    <div class="page-body home-body">
      <div class="home-stats">
        <div v-for="s in stats" :key="s.key" class="home-stat-card">
          <div class="home-stat-label">{{ s.label }}</div>
          <div class="home-stat-value" :style="{ color: s.color }">{{ s.value }}</div>
        </div>
      </div>

      <div class="home-tip">
        从左侧进入「设备管理」开始管理 BMC；「硬件信息」采集资产，「Redfish 调试」验证原始接口。
      </div>
    </div>
  </div>
</template>

<style scoped>
.home-page :deep(.home-head) {
  padding: 18px 20px 12px;
  border-bottom: none;
  gap: 12px;
}

.home-head-icon {
  width: 40px !important;
  height: 40px !important;
  font-size: 18px !important;
  border-radius: 8px !important;
}

.home-page :deep(.home-head h1) {
  font-size: 22px;
  font-weight: 700;
  letter-spacing: 0.01em;
}

.home-page :deep(.home-head p) {
  margin-top: 4px;
  font-size: 14px;
  line-height: 1.5;
}

.home-body {
  padding: 8px 20px 24px !important;
}

.home-stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.home-stat-card {
  background: #fff;
  border: 1px solid #e5e7eb;
  border-radius: 10px;
  padding: 20px 22px;
  min-height: 118px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
}

.home-stat-label {
  font-size: 14px;
  color: #6b7280;
  line-height: 1.4;
}

.home-stat-value {
  margin-top: 14px;
  font-size: 36px;
  font-weight: 700;
  line-height: 1;
  letter-spacing: -0.02em;
}

.home-tip {
  margin-top: 20px;
  padding: 18px 20px;
  border: 1px dashed #c9ced6;
  border-radius: 10px;
  background: #fafafa;
  color: #4b5563;
  font-size: 14px;
  line-height: 1.7;
}

@media (max-width: 1100px) {
  .home-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
