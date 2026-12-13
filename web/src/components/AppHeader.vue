<script setup lang="ts">
import { Dropdown, message } from "ant-design-vue";
import {
  InfoCircleOutlined,
  SettingOutlined,
} from "@ant-design/icons-vue";

const emit = defineEmits<{
  open: [key: string];
}>();

function noop(label: string) {
  message.info(`${label}（开发中）`);
}

const fileMenu = {
  items: [
    { key: "import", label: "导入", onClick: () => noop("导入") },
    { key: "export", label: "导出", onClick: () => noop("导出") },
  ],
};
const toolMenu = {
  items: [
    { key: "discover", label: "设备发现", onClick: () => emit("open", "discovery") },
    { key: "redfish", label: "Redfish 调试", onClick: () => emit("open", "redfish") },
  ],
};
const viewMenu = {
  items: [
    { key: "devices", label: "设备管理", onClick: () => emit("open", "devices") },
    { key: "home", label: "主页", onClick: () => emit("open", "home") },
  ],
};
const helpMenu = {
  items: [
    { key: "about", label: "关于", onClick: () => message.info("BMCTool 0.1.0") },
  ],
};
</script>

<template>
  <header class="header menubar">
    <div class="header-left">
      <div class="header-menus">
        <Dropdown :menu="fileMenu" placement="bottomLeft">
          <button type="button" class="menu-item">文件(F)</button>
        </Dropdown>
        <Dropdown :menu="toolMenu" placement="bottomLeft">
          <button type="button" class="menu-item">工具(T)</button>
        </Dropdown>
        <Dropdown :menu="viewMenu" placement="bottomLeft">
          <button type="button" class="menu-item">视图(V)</button>
        </Dropdown>
        <Dropdown :menu="helpMenu" placement="bottomLeft">
          <button type="button" class="menu-item">帮助(H)</button>
        </Dropdown>
      </div>
    </div>
    <div class="header-right">
      <button type="button" class="menu-action" @click="emit('open', 'settings')">
        <SettingOutlined />
        <span>设置</span>
      </button>
      <button
        type="button"
        class="menu-action"
        @click="message.info('BMCTool — 离线带外运维工具箱')"
      >
        <InfoCircleOutlined />
        <span>关于</span>
      </button>
    </div>
  </header>
</template>
