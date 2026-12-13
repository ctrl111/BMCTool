<script setup lang="ts">
import {
  AlertOutlined,
  ApiOutlined,
  AuditOutlined,
  CloudServerOutlined,
  DatabaseOutlined,
  DesktopOutlined,
  FileTextOutlined,
  HomeOutlined,
  SearchOutlined,
  SettingOutlined,
  ToolOutlined,
} from "@ant-design/icons-vue";
import { navGroups } from "../nav";

defineProps<{ active: string }>();
const emit = defineEmits<{ select: [key: string] }>();

const iconMap: Record<string, unknown> = {
  home: HomeOutlined,
  desktop: DesktopOutlined,
  api: ApiOutlined,
  tool: ToolOutlined,
  database: DatabaseOutlined,
  audit: AuditOutlined,
  alert: AlertOutlined,
  cloud: CloudServerOutlined,
  search: SearchOutlined,
  file: FileTextOutlined,
  setting: SettingOutlined,
};
</script>

<template>
  <aside class="sidebar">
    <div v-for="group in navGroups" :key="group.title">
      <div class="nav-group-title">{{ group.title }}</div>
      <button
        v-for="item in group.items"
        :key="item.key"
        class="nav-item"
        :class="{ active: active === item.key }"
        @click="emit('select', item.key)"
      >
        <component :is="iconMap[item.icon || 'home']" />
        <span>{{ item.label }}</span>
      </button>
    </div>
  </aside>
</template>
