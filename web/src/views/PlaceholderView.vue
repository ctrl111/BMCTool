<script setup lang="ts">
defineProps<{ title: string; desc: string }>();
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="page-head-icon">…</div>
      <div>
        <h1>{{ title }}</h1>
        <p>{{ desc }}</p>
      </div>
    </div>
    <div class="page-body">
      <div class="placeholder-card">该模块界面已预留，功能将按里程碑逐步接入。</div>
    </div>
  </div>
</template>
