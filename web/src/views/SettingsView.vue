<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Input,
  Radio,
  RadioGroup,
  Space,
  Tag,
  message,
} from "ant-design-vue";
import {
  FolderOpenOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
} from "@ant-design/icons-vue";
import { getSettings, saveSettings, type AppSettings } from "../api/settings";

const loading = ref(false);
const saving = ref(false);
const meta = ref<Pick<AppSettings, "configPath" | "dataDirAbs" | "activeListen" | "restartRequired"> | null>(
  null,
);

const form = reactive({
  listen: "127.0.0.1:8080",
  dataDir: "data",
  defaultInsecureTls: false,
  credentialStore: "memory" as string,
  rememberCredentials: false,
});

const snapshot = ref("");

const dirty = computed(() => JSON.stringify(form) !== snapshot.value);

const listenNeedsRestart = computed(() => {
  if (!meta.value) return false;
  return form.listen.trim() !== meta.value.activeListen;
});

function applySettings(s: AppSettings) {
  form.listen = s.listen;
  form.dataDir = s.dataDir;
  form.defaultInsecureTls = s.defaultInsecureTls;
  form.credentialStore = s.credentialStore || "memory";
  form.rememberCredentials = s.rememberCredentials;
  meta.value = {
    configPath: s.configPath,
    dataDirAbs: s.dataDirAbs,
    activeListen: s.activeListen,
    restartRequired: s.restartRequired,
  };
  snapshot.value = JSON.stringify(form);
}

async function load() {
  loading.value = true;
  try {
    const s = await getSettings();
    applySettings(s);
  } catch (e) {
    message.error(e instanceof Error ? e.message : "加载设置失败");
  } finally {
    loading.value = false;
  }
}

async function onSave() {
  saving.value = true;
  try {
    const s = await saveSettings({
      listen: form.listen.trim(),
      dataDir: form.dataDir.trim(),
      defaultInsecureTls: form.defaultInsecureTls,
      credentialStore: form.credentialStore,
      rememberCredentials: form.rememberCredentials,
    });
    applySettings(s);
    if (s.restartRequired) {
      message.warning("设置已保存。监听地址变更需重启 BMCTool 后生效");
    } else {
      message.success("设置已保存");
    }
  } catch (e) {
    message.error(e instanceof Error ? e.message : "保存失败");
  } finally {
    saving.value = false;
  }
}

function onReset() {
  if (!snapshot.value) return;
  Object.assign(form, JSON.parse(snapshot.value));
}

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="page settings-page">
    <div class="page-head settings-head">
      <div class="page-head-icon"><SettingOutlined /></div>
      <div class="settings-head-main">
        <div class="settings-title-row">
          <h1>系统设置</h1>
          <Tag v-if="dirty" color="processing">未保存</Tag>
          <Tag v-else-if="meta?.restartRequired" color="warning">需重启</Tag>
        </div>
        <p>监听地址、数据目录与凭据策略</p>
      </div>
      <div class="settings-head-actions">
        <Space>
          <Button :loading="loading" @click="load">
            <template #icon><ReloadOutlined /></template>
            刷新
          </Button>
          <Button :disabled="!dirty || saving" @click="onReset">重置</Button>
          <Button type="primary" :loading="saving" :disabled="!dirty" @click="onSave">
            <template #icon><SaveOutlined /></template>
            保存
          </Button>
        </Space>
      </div>
    </div>

    <div class="page-body settings-body">
      <Alert
        v-if="meta?.restartRequired || listenNeedsRestart"
        type="warning"
        show-icon
        style="margin-bottom: 12px"
        message="监听地址变更后需重启进程才会绑定新端口"
        :description="
          meta
            ? `当前实际监听：${meta.activeListen}；已保存/编辑中的地址：${form.listen}`
            : undefined
        "
      />

      <div class="settings-grid">
        <Card size="small" title="服务与存储" class="settings-card">
          <div class="form-grid">
            <label>监听地址</label>
            <Input
              v-model:value="form.listen"
              placeholder="127.0.0.1:8080"
              :disabled="loading"
            />
            <label>数据目录</label>
            <Input
              v-model:value="form.dataDir"
              placeholder="data"
              :disabled="loading"
            >
              <template #prefix><FolderOpenOutlined /></template>
            </Input>
          </div>
          <div class="muted-text tip">
            默认仅绑定本机回环地址，避免无意暴露到局域网。数据目录用于 DHCP 状态等本地文件；相对路径相对于进程工作目录。
          </div>
          <div v-if="meta" class="meta-block">
            <div><span class="meta-k">配置文件</span>{{ meta.configPath }}</div>
            <div v-if="meta.dataDirAbs">
              <span class="meta-k">数据目录（绝对路径）</span>{{ meta.dataDirAbs }}
            </div>
            <div><span class="meta-k">当前监听</span>{{ meta.activeListen }}</div>
          </div>
        </Card>

        <Card size="small" title="凭据策略" class="settings-card">
          <div class="section-label">存储方式</div>
          <RadioGroup v-model:value="form.credentialStore" :disabled="loading" class="store-radios">
            <Radio value="memory">仅内存缓存（进程结束即清除）</Radio>
            <Radio value="os">本机安全存储（Windows DPAPI / 系统钥匙串，规划中）</Radio>
          </RadioGroup>
          <div class="form-checks">
            <Checkbox v-model:checked="form.rememberCredentials" :disabled="loading">
              允许记住 BMC 登录凭据（需配合本机安全存储）
            </Checkbox>
            <Checkbox v-model:checked="form.defaultInsecureTls" :disabled="loading">
              Redfish 连接默认忽略 TLS 证书错误
            </Checkbox>
          </div>
          <div class="muted-text tip">
            当前版本凭据仍主要在会话内存中持有；选择「本机安全存储」会写入偏好，待密钥库接入后生效。生产环境请谨慎开启忽略证书。
          </div>
        </Card>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings-head {
  justify-content: space-between;
}

.settings-head-main {
  flex: 1;
  min-width: 0;
}

.settings-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.settings-head-actions {
  flex-shrink: 0;
}

.settings-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  align-items: start;
}

.settings-card :deep(.ant-card-head) {
  min-height: 38px;
  padding: 0 12px;
  font-weight: 600;
}

.settings-card :deep(.ant-card-body) {
  padding: 12px;
}

.form-grid {
  display: grid;
  grid-template-columns: 88px 1fr;
  gap: 8px 10px;
  align-items: center;
}

.form-grid label {
  color: #6b7280;
  font-size: 13px;
}

.form-checks {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 12px;
}

.section-label {
  color: #6b7280;
  font-size: 13px;
  margin-bottom: 8px;
}

.store-radios {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.muted-text {
  color: #6b7280;
  font-size: 12px;
  line-height: 1.6;
}

.tip {
  margin-top: 12px;
}

.meta-block {
  margin-top: 12px;
  padding: 10px 12px;
  background: #fafafa;
  border: 1px solid #f0f0f0;
  border-radius: 4px;
  font-size: 12px;
  color: #4b5563;
  line-height: 1.7;
  word-break: break-all;
}

.meta-k {
  display: inline-block;
  min-width: 120px;
  color: #9ca3af;
  margin-right: 8px;
}

@media (max-width: 960px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }

  .settings-head {
    flex-wrap: wrap;
    gap: 10px;
  }
}
</style>
