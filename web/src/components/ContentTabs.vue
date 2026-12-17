<script setup lang="ts">
import { CloseOutlined } from "@ant-design/icons-vue";
import { pageMeta } from "../nav";

defineProps<{
  tabs: string[];
  active: string;
}>();

const emit = defineEmits<{
  select: [key: string];
  close: [key: string];
}>();

function titleOf(key: string) {
  return pageMeta[key]?.title || key;
}
</script>

<template>
  <div class="tabs-bar">
    <button
      v-for="key in tabs"
      :key="key"
      class="tab"
      :class="{ active: active === key }"
      @click="emit('select', key)"
    >
      <span>{{ titleOf(key) }}</span>
      <CloseOutlined
        v-if="key !== 'home'"
        class="close"
        @click.stop="emit('close', key)"
      />
    </button>
  </div>
</template>
