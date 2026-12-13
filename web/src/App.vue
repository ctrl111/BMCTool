<script setup lang="ts">
import { computed, ref } from "vue";
import AppHeader from "./components/AppHeader.vue";
import AppSidebar from "./components/AppSidebar.vue";
import ContentTabs from "./components/ContentTabs.vue";
import HomeView from "./views/HomeView.vue";
import DevicesView from "./views/DevicesView.vue";
import RedfishView from "./views/RedfishView.vue";
import DhcpView from "./views/DhcpView.vue";
import DiscoveryView from "./views/DiscoveryView.vue";
import PlaceholderView from "./views/PlaceholderView.vue";
import { pageMeta } from "./nav";

const active = ref("devices");
const tabs = ref<string[]>(["home", "devices"]);

const meta = computed(() => pageMeta[active.value] || { title: active.value, desc: "" });

function openPage(key: string) {
  if (!tabs.value.includes(key)) tabs.value.push(key);
  active.value = key;
}

function closeTab(key: string) {
  if (key === "home") return;
  const idx = tabs.value.indexOf(key);
  if (idx < 0) return;
  tabs.value.splice(idx, 1);
  if (active.value === key) {
    active.value = tabs.value[Math.max(0, idx - 1)] || "home";
  }
}
</script>

<template>
  <div class="shell">
    <AppHeader @open="openPage" />
    <div class="body">
      <AppSidebar :active="active" @select="openPage" />
      <div class="main">
        <ContentTabs
          :tabs="tabs"
          :active="active"
          @select="openPage"
          @close="closeTab"
        />
        <div class="content">
          <HomeView v-if="active === 'home'" />
          <DevicesView v-else-if="active === 'devices'" />
          <RedfishView v-else-if="active === 'redfish'" />
          <DhcpView v-else-if="active === 'dhcp'" />
          <DiscoveryView v-else-if="active === 'discovery'" />
          <PlaceholderView v-else :title="meta.title" :desc="meta.desc" />
        </div>
      </div>
    </div>
  </div>
</template>
