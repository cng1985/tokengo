<script setup>
import { inject, ref, watch, nextTick, onBeforeUnmount, computed } from "vue";
import { Bot, Send, Square, Plus, MessagesSquare } from "lucide-vue-next";
import { readChat } from "./stream";
const props = defineProps({ models: Array });
const emit = defineEmits(["configure"]);
const { api } = inject("app");
const alias = ref(""),
  messages = ref([]),
  input = ref(""),
  panel = ref(),
  pending = ref(false);
let controller;
const current = computed(() =>
  props.models.find((m) => m.Alias === alias.value),
);
watch(
  () => props.models,
  (ms) => {
    if (!ms.some((m) => m.Alias === alias.value))
      alias.value = ms[0]?.Alias || "";
  },
  { immediate: true },
);
watch(() => JSON.stringify(current.value), reset);
function reset() {
  controller?.abort();
  messages.value = [];
  input.value = "";
}
onBeforeUnmount(() => controller?.abort());
function bottom() {
  nextTick(() => {
    if (panel.value) panel.value.scrollTop = panel.value.scrollHeight;
  });
}
async function send() {
  const text = input.value.trim();
  if (!text || pending.value || !current.value) return;
  const history = messages.value
    .filter((m) => !m.incomplete)
    .slice(-62)
    .map(({ role, content }) => ({ role, content }));
  const question = { role: "user", content: text };
  history.push(question);
  messages.value.push(question, { role: "assistant", content: "" });
  const answer = messages.value.at(-1);
  const user = messages.value.at(-2);
  pending.value = true;
  input.value = "";
  bottom();
  controller = new AbortController();
  try {
    const r = await api(
      "chat",
      { model: alias.value, messages: history },
      "POST",
      { stream: true, signal: controller.signal },
    );
    await readChat(
      r,
      (t) => {
        answer.content += t;
        bottom();
      },
      (u) => (answer.tokens = u.total_tokens),
    );
  } catch (e) {
    if (!messages.value.includes(answer)) return;
    user.incomplete = answer.incomplete = true;
    answer.note = controller.signal.aborted ? "已停止生成" : e.message;
    if (!answer.content) input.value = text;
    bottom();
  } finally {
    pending.value = false;
  }
}
function keydown(e) {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    send();
  }
}
defineExpose({
  select(value) {
    alias.value = value;
  },
});
</script>
<template>
  <article class="chat">
    <div v-if="!models.length" class="welcome">
      <MessagesSquare /><b>先添加一个对话模型</b>
      <p>请在模型配置中连接统一模型与供应商，并启用这三项配置。</p>
      <button class="primary" @click="emit('configure')">添加模型</button>
    </div>
    <template v-else>
      <div class="row toolbar">
        <select aria-label="选择对话模型" v-model="alias" :disabled="pending">
          <option v-for="m in models" :key="m.ID" :value="m.Alias">
            {{ m.Alias }} · {{ m.Provider }}
          </option></select
        ><button @click="reset" :disabled="pending"><Plus />新对话</button>
      </div>
      <div class="history" ref="panel" role="log" aria-label="对话消息">
        <div class="welcome" v-if="!messages.length">
          <Bot /><b>和 {{ alias }} 开始对话</b>
          <p>消息仅保留在当前页面。切换模型或刷新会清空对话。</p>
          <button class="prompt" @click="input = '你好，请简单介绍一下自己。'">
            请简单介绍一下自己
          </button>
        </div>
        <div v-for="(m, i) in messages" :key="i" class="msg" :class="m.role">
          <small>{{ m.role === "user" ? "你" : alias }}</small>
          <div v-if="m.content">{{ m.content }}</div>
          <span v-else-if="!m.note">正在生成…</span>
          <small v-if="m.tokens != null">本次用量 {{ m.tokens }} Tokens</small>
          <small v-if="m.note" role="alert">{{ m.note }}</small>
        </div>
      </div>
      <form class="compose" @submit.prevent="send">
        <textarea
          v-model="input"
          aria-label="消息"
          placeholder="输入消息，Shift + Enter 换行"
          rows="2"
          maxlength="32000"
          @keydown="keydown"
          :disabled="pending"
        ></textarea>
        <button v-if="pending" type="button" @click="controller.abort()">
          <Square />停止
        </button>
        <button v-else class="primary" :disabled="!input.trim()">
          <Send />发送
        </button>
      </form>
      <small>每次携带最近 31 轮完整对话，按服务商规则计费。</small>
    </template>
  </article>
</template>
<style scoped>
.chat {
  padding: 20px;
}
.toolbar select {
  width: min(68%, 350px);
  height: 42px;
  margin: 0;
}
.history {
  height: clamp(300px, 45vh, 580px);
  overflow: auto;
  margin: 14px 0;
  padding: 10px;
  background: #f7f9fe;
  border-radius: 14px;
  overscroll-behavior: contain;
}
.welcome {
  min-height: 270px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  overflow-wrap: anywhere;
}
.welcome > svg {
  width: 48px;
  height: 48px;
  color: #3166ef;
  padding: 9px;
  background: #e6eeff;
  border-radius: 16px;
  margin-bottom: 10px;
}
.welcome b {
  font-size: 19px;
  max-width: 100%;
}
.prompt {
  background: white;
  border: 1px solid #d7e3ff;
  border-radius: 20px;
  padding: 7px 15px;
}
.msg {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  margin: 9px;
}
.msg.user {
  align-items: flex-end;
}
.msg div {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-width: 90%;
  border-radius: 4px 14px 14px;
  padding: 10px 16px;
  background: white;
  border: 1px solid #e4eaff;
}
.msg.user div {
  border-radius: 14px 4px 14px 14px;
  background: #235df7;
  color: white;
}
small {
  display: block;
  margin: 5px 0;
  color: #657596;
  overflow-wrap: anywhere;
}
.compose {
  display: flex;
  align-items: center;
  gap: 10px;
  border: 1px solid #c8d5ec;
  padding: 10px;
  border-radius: 13px;
}
.compose:focus-within {
  border-color: #326bff;
}
textarea {
  flex: 1;
  min-width: 0;
  resize: vertical;
  font: inherit;
  color: inherit;
  border: 0;
  outline: 0;
}
@media (max-width: 600px) {
  .chat {
    padding: 12px;
  }
  .compose .primary {
    padding: 9px;
  }
}
</style>
