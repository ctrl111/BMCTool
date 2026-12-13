<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

const props = withDefaults(
  defineProps<{
    modelValue?: number;
    minTop?: number;
    minBottom?: number;
    storageKey?: string;
  }>(),
  {
    modelValue: 260,
    minTop: 200,
    minBottom: 180,
    storageKey: "",
  },
);

const emit = defineEmits<{
  "update:modelValue": [value: number];
}>();

const root = ref<HTMLElement | null>(null);
const bottomH = ref(props.modelValue);
const dragging = ref(false);

function clamp(h: number, total: number) {
  const maxBottom = Math.max(props.minBottom, total - props.minTop - 6);
  return Math.min(maxBottom, Math.max(props.minBottom, Math.round(h)));
}

function persist() {
  if (!props.storageKey) return;
  try {
    localStorage.setItem(props.storageKey, String(bottomH.value));
  } catch {
    // ignore
  }
}

function load() {
  if (!props.storageKey) return;
  try {
    const raw = localStorage.getItem(props.storageKey);
    if (!raw) return;
    const n = Number(raw);
    if (Number.isFinite(n)) bottomH.value = n;
  } catch {
    // ignore
  }
}

function apply(h: number) {
  if (!root.value) {
    bottomH.value = h;
  } else {
    bottomH.value = clamp(h, root.value.getBoundingClientRect().height);
  }
  emit("update:modelValue", bottomH.value);
}

function onPointerDown(e: PointerEvent) {
  const el = e.currentTarget as HTMLElement;
  el.setPointerCapture(e.pointerId);
  dragging.value = true;
}

function onPointerMove(e: PointerEvent) {
  if (!dragging.value || !root.value) return;
  const rect = root.value.getBoundingClientRect();
  apply(rect.bottom - e.clientY);
}

function onPointerUp(e: PointerEvent) {
  if (!dragging.value) return;
  dragging.value = false;
  try {
    (e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
  } catch {
    // ignore
  }
  persist();
}

function onResize() {
  apply(bottomH.value);
}

onMounted(() => {
  load();
  onResize();
  window.addEventListener("resize", onResize);
});

onBeforeUnmount(() => {
  window.removeEventListener("resize", onResize);
});

watch(
  () => props.modelValue,
  (v) => {
    if (v !== bottomH.value) apply(v);
  },
);
</script>

<template>
  <div ref="root" class="vsplit" :class="{ dragging }">
    <div class="vsplit-top">
      <slot name="top" />
    </div>
    <div
      class="vsplit-handle"
      title="拖动调整上下区域高度"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <span class="vsplit-grip" />
    </div>
    <div class="vsplit-bottom" :style="{ height: `${bottomH}px` }">
      <slot name="bottom" />
    </div>
  </div>
</template>

<style scoped>
.vsplit {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
}

.vsplit-top {
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.vsplit-handle {
  flex: 0 0 8px;
  cursor: row-resize;
  position: relative;
  background: transparent;
  z-index: 2;
  touch-action: none;
  user-select: none;
}

.vsplit-handle::before {
  content: "";
  position: absolute;
  left: 0;
  right: 0;
  top: 3px;
  height: 1px;
  background: #e5e7eb;
}

.vsplit-handle:hover::before,
.vsplit.dragging .vsplit-handle::before {
  background: #1677ff;
  height: 2px;
  top: 3px;
}

.vsplit-grip {
  position: absolute;
  left: 50%;
  top: 50%;
  width: 40px;
  height: 4px;
  transform: translate(-50%, -50%);
  border-radius: 999px;
  background: #d1d5db;
}

.vsplit-handle:hover .vsplit-grip,
.vsplit.dragging .vsplit-grip {
  background: #1677ff;
}

.vsplit-bottom {
  flex: 0 0 auto;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.vsplit.dragging,
.vsplit.dragging * {
  cursor: row-resize !important;
  user-select: none !important;
}
</style>
