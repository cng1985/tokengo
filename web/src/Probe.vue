<script setup>
import { ref, inject, onMounted } from "vue";
const props = defineProps({ model: Object });
const emit = defineEmits(["close", "chat"]);
const { api } = inject("app");
const mode = ref("chat"),
  result = ref(),
  error = ref(""),
  running = ref(false),
  dialog = ref();
onMounted(() => dialog.value.showModal());
async function test() {
  if (running.value) return;
  running.value = true;
  error.value = "";
  result.value = null;
  try {
    result.value = await api("models/test", {
      model: props.model.Alias,
      BindingID: props.model.BindingID,
      mode: mode.value,
    });
  } catch (e) {
    error.value = e.message;
  } finally {
    running.value = false;
  }
}
</script>
<template>
  <dialog
    ref="dialog"
    @close="emit('close')"
    @cancel="running && $event.preventDefault()"
  >
    <h2>测试模型配置</h2>
    <b>{{ model.Alias }}</b>
    <p>{{ model.Provider }} · {{ model.Name }}</p>
    <label
      >测试接口<select
        v-model="mode"
        :disabled="running"
        @change="
          result = null;
          error = '';
        "
      >
        <option value="chat">聊天 · Chat Completions</option>
        <option value="responses">响应 · Responses</option>
        <option value="tools">函数工具 · Chat Completions</option>
        <option value="responses_tools">函数工具 · Responses</option>
        <option value="embeddings">向量 · Embeddings</option>
      </select></label
    >
    <p v-if="mode.endsWith('tools')">
      要求模型调用测试函数，检查调用 ID、函数名和参数。不会执行外部工具。
    </p>
    <p>将向服务商发送简短请求，可能产生少量费用。</p>
    <p v-if="result" role="status" class="success">
      测试通过 · {{ result.latency_ms }} ms ·
      {{ result.usage ? result.usage.total + " Tokens" : "未返回用量" }}
    </p>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="row">
      <button @click="dialog.close()" :disabled="running">关闭</button>
      <button
        v-if="result && mode === 'chat' && !model.Secondary"
        class="primary"
        @click="emit('chat', model.Alias)"
      >
        开始对话
      </button>
      <button v-else class="primary" @click="test" :disabled="running">
        {{ running ? "测试中…" : error || result ? "重新测试" : "开始测试" }}
      </button>
    </div>
  </dialog>
</template>
<style scoped>
dialog {
  border: none;
  border-radius: 18px;
  padding: 28px;
  width: min(92%, 450px);
  color: inherit;
  overflow-wrap: anywhere;
}
dialog::backdrop {
  background: #10204865;
}
p {
  color: #637291;
}
.success {
  color: #047950;
  background: #e6f8f1;
  padding: 12px;
  border-radius: 8px;
}
</style>
