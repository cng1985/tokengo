<script setup>
import { computed, inject, onMounted, onUnmounted, ref, watch } from "vue";
const props = defineProps({ target: String });
const { api, run, busy } = inject("app");
const user = ref(props.target),
  content = ref(false),
  state = ref(),
  filter = ref("");
const entries = computed(
  () =>
    state.value?.entries.filter((x) =>
      x.request_id.includes(filter.value.trim()),
    ) || [],
);
const time = (v) => new Date(v).toLocaleTimeString("zh-CN", { hour12: false });
let timer,
  disposed = false;
function update(body) {
  run(async () => {
    const next = await api("admin/debug", body);
    if (disposed) return;
    clearTimeout(timer);
    state.value = next;
    if (next.user_id) {
      timer = setTimeout(
        () => {
          state.value = { entries: [] };
          content.value = false;
        },
        Math.max(0, next.expires - Date.now()),
      );
    } else {
      content.value = false;
      filter.value = "";
    }
  });
}
function start() {
  if (
    content.value &&
    !confirm(
      "将显示该用户的对话、模型回复及上游错误详情，可能包含隐私信息。请确认已获授权并使用测试数据。",
    )
  )
    return;
  update({
    enabled: true,
    user_id: Number(user.value),
    content: content.value,
  });
}
onMounted(() => {
  // Session restoration can still hold the shared action lock on a deep link.
  if (!busy.value) update();
  else watch(busy, () => update(), { once: true });
});
onUnmounted(() => {
  disposed = true;
  clearTimeout(timer);
});
</script>
<template>
  <article class="debug" v-if="state">
    <div class="bar">
      <h3>请求调试</h3>
      <span :class="{ live: state.user_id }">{{
        state.user_id ? "采集中" : "已关闭"
      }}</span>
      <button :disabled="busy" @click="update()">刷新记录</button>
    </div>
    <template v-if="!state.user_id">
      <p>
        从用户管理选择“调试”，或输入用户 ID。仅记录开启后发往上游的 HTTP
        推理请求，自动重试会逐次显示。
      </p>
      <form class="bar" @submit.prevent="start">
        <input
          aria-label="用户 ID"
          placeholder="用户 ID"
          type="number"
          min="1"
          required
          v-model="user"
        />
        <label
          ><input type="checkbox" v-model="content" />
          包含对话正文和错误详情</label
        >
        <button class="primary" :disabled="busy || !user">开启 15 分钟</button>
      </form>
    </template>
    <template v-else>
      <p>
        用户 #{{ state.user_id }} ·
        {{ state.content ? "包含正文" : "已隐藏正文" }} ·
        {{ time(state.expires) }} 自动关闭
      </p>
      <div class="bar">
        <input
          v-model="filter"
          type="search"
          placeholder="按请求 ID 筛选"
          aria-label="按请求 ID 筛选"
        />
        <span>{{ entries.length }} 条</span>
        <button
          class="end"
          :disabled="busy"
          @click="update({ enabled: false })"
        >
          关闭并清空
        </button>
      </div>
      <p v-if="!entries.length" class="empty">
        {{
          filter ? "没有匹配的请求" : "请发起一次请求，完成后点击“刷新记录”。"
        }}
      </p>
      <details
        v-for="item in entries"
        :key="item.request_id + '-' + item.attempt"
      >
        <summary>
          <strong :class="{ bad: !item.status || item.status >= 400 }">{{
            item.status || "连接失败"
          }}</strong>
          {{ time(item.at) }} · {{ item.alias }} · {{ item.provider }}
          {{ item.endpoint }} · 第 {{ item.attempt }} 次 ·
          {{ item.elapsed_ms }} ms
          <small>{{ item.request_id }}</small>
        </summary>
        <p v-if="item.truncated">响应超过采集上限，内容不完整。</p>
        <section
          v-for="(title, field) in {
            client: '客户端参数',
            request: '上游请求参数',
            response: '上游响应',
          }"
          :key="field"
        >
          <b>{{ title }}</b>
          <pre>{{ JSON.stringify(item[field], null, 2) }}</pre>
        </section>
      </details>
    </template>
    <p class="foot">
      仅在当前服务内存保留最近 50 次尝试。到期、关闭或重启会清空。每段最多 32
      KiB，文件和二进制内容不采集。请勿在测试对话中输入敏感信息。
    </p>
  </article>
</template>
<style scoped>
.debug {
  overflow-wrap: anywhere;
}
.bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
}
.bar button {
  margin-left: auto;
}
.bar span {
  font-size: 13px;
  color: #536786;
  background: #edf2fa;
  padding: 5px 10px;
  border-radius: 18px;
}
.bar .live,
strong {
  color: #087056;
  background: #e6f8ef;
}
strong {
  padding: 3px 7px;
  border-radius: 5px;
}
.bad,
.end {
  color: #b52839;
}
.bad {
  background: #fff1ef;
}
input[type="number"],
input[type="search"] {
  border: 1px solid #cfdbef;
  border-radius: 8px;
  padding: 10px;
  width: min(100%, 270px);
}
input[type="checkbox"] {
  width: auto;
  vertical-align: middle;
}
label {
  display: flex;
  align-items: center;
  gap: 6px;
}
details {
  border-top: 1px solid #e4eaf5;
  margin-top: 12px;
}
summary {
  cursor: pointer;
  line-height: 1.9;
  padding: 12px 0;
}
small {
  display: block;
  color: #63718b;
  font-family: monospace;
}
pre {
  color: #182946;
  display: block;
  background: #f6f8fc;
  white-space: pre-wrap;
  overflow: auto;
  max-height: 320px;
  padding: 14px;
  margin: 8px 0 18px;
  font-size: 13px;
}
.empty {
  padding: 28px 0;
  text-align: center;
}
.foot {
  font-size: 13px;
  margin: 24px 0 0;
}
</style>
