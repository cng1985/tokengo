<script setup>
import { ref, inject, watch, computed } from "vue";
import { RefreshCw, BarChart3 } from "lucide-vue-next";
const props = defineProps({ admin: Boolean, initialKey: Object });
const { api } = inject("app");
const selected = ref(props.initialKey ?? null);
const view = ref(selected.value ? "key" : "model");
const byKey = computed(() => view.value === "key" && !selected.value);
function switchView(next, item = null) {
  view.value = next;
  selected.value = item;
  page.value = 1;
}
function keyName(row) {
  return row.key_id === "0"
    ? "历史未归属"
    : `#${row.key_id} · ${row.key_label}…`;
}
const days = ref(7),
  page = ref(1),
  data = ref(null),
  loading = ref(false),
  error = ref("");
const labels = { api: "API", chat: "对话", test: "配置测试" };
function num(n) {
  return n.toLocaleString("zh-CN");
}
let serial = 0;
async function load() {
  const id = ++serial;
  loading.value = true;
  error.value = "";
  try {
    const res = await api(
      (props.admin ? "admin/" : "") +
        "usage?days=" +
        days.value +
        "&page=" +
        page.value +
        (byKey.value
          ? "&group=key"
          : selected.value
            ? "&key_id=" + selected.value.key_id
            : ""),
    );
    if (id === serial) data.value = res;
  } catch (e) {
    if (id === serial) error.value = e.message;
  } finally {
    if (id === serial) loading.value = false;
  }
}
watch([days, page, view, selected], load, { immediate: true });
</script>
<template>
  <article class="usage">
    <div class="row">
      <b><BarChart3 /> {{ admin ? "全站用量" : "我的用量" }}</b>
      <div class="filters">
        <select v-model="days" @change="page = 1" aria-label="统计周期">
          <option :value="1">今天</option>
          <option :value="7">近 7 天</option>
          <option :value="30">近 30 天</option>
          <option :value="0">全部时间</option></select
        ><button @click="load" :disabled="loading"><RefreshCw />刷新</button>
      </div>
    </div>
    <div class="views" aria-label="统计维度" role="group">
      <button :aria-pressed="view === 'model'" @click="switchView('model')">
        按模型
      </button>
      <button :aria-pressed="view === 'key'" @click="switchView('key')">
        按密钥
      </button>
    </div>
    <div v-if="selected" class="row detail">
      <b>{{ keyName(selected) }} · 模型明细</b>
      <button @click="switchView('key')">返回密钥汇总</button>
    </div>
    <small v-else-if="byKey"
      >仅统计代理 API
      调用，含已撤销密钥的历史用量。点击密钥查看模型明细。</small
    >
    <p v-if="loading">正在读取用量…</p>
    <p v-else-if="error" role="alert">{{ error }}</p>
    <template v-else-if="data">
      <div class="metrics">
        <div
          v-for="[key, name] in [
            ['total', '总 Token'],
            ['input', '输入 Token'],
            ['output', '输出 Token'],
            ['requests', '请求次数'],
          ]"
          :key="key"
        >
          <span>{{ name }}</span><strong>{{ num(data.summary[key]) }}</strong>
        </div>
      </div>
      <p>
        按 UTC 自然日汇总 · 失败 {{ num(data.summary.failures) }} 次 ·
        未返回用量 {{ num(data.summary.missing) }} 次（含部分失败请求）
      </p>
      <div v-if="data.rows.length" class="grid">
        <slot
          :rows="data.rows"
          :labels="labels"
          :by-key="byKey"
          :key-name="keyName"
          :open-key="(row) => switchView('key', row)"
          ><table>
            <thead>
              <tr>
                <th v-if="byKey">代理密钥</th>
                <template v-else
                  ><th>模型别名</th>
                  <th>来源</th></template
                >
                <th>请求</th>
                <th>失败</th>
                <th>未报告</th>
                <th>输入</th>
                <th>输出</th>
                <th>总 Token</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in data.rows" :key="i">
                <td v-if="byKey">
                  <button class="key-link" @click="switchView('key', r)">
                    {{ keyName(r) }}
                  </button>
                </td>
                <template v-else
                  ><td>
                    {{ r.alias }}<small>{{ r.provider }}</small>
                  </td>
                  <td>{{ labels[r.origin] }}</td></template
                >
                <td
                  v-for="k in [
                    'requests',
                    'failures',
                    'missing',
                    'input',
                    'output',
                    'total',
                  ]"
                  :key="k"
                >
                  {{ num(r[k]) }}
                </td>
              </tr>
            </tbody>
          </table></slot
        >
      </div>
      <p v-else class="empty">此时段暂无调用记录</p>
      <div v-if="page > 1 || data.more" class="row">
        <button :disabled="page === 1" @click="page--">上一页</button>第
        {{ page }} 页<button :disabled="!data.more" @click="page++">
          下一页
        </button>
      </div>
      <small
        >仅统计启用后服务商报告的用量。流式 API 请设置
        stream_options.include_usage 为 true。实际费用以服务商账单为准。</small
      >
    </template>
  </article>
</template>
<style scoped>
.views {
  display: inline-flex;
  padding: 4px;
  margin: 16px 0 6px;
  background: #f1f5fd;
  border-radius: 10px;
}
.views button,
.key-link {
  background: transparent;
  color: #53658c;
  border: 0;
  padding: 7px 16px;
}
.views button[aria-pressed="true"] {
  background: white;
  color: #1c59eb;
  box-shadow: 0 1px 4px #18326a1a;
}
.key-link {
  color: #1c59eb;
  padding: 4px 0;
}
.key-link:hover {
  text-decoration: underline;
}
.detail {
  margin-top: 12px;
}
.usage b,
.filters {
  display: flex;
  align-items: center;
  gap: 10px;
}
.filters select {
  margin: 0;
  width: auto;
  height: 39px;
}
.metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin: 22px 0 12px;
}
.metrics div {
  border: 1px solid #e0e7f5;
  padding: 16px;
  border-radius: 12px;
  color: #63718e;
  font-size: 13px;
}
.metrics div:first-child {
  background: #eef4ff;
  color: #1c59eb;
  border-color: #cddfff;
}
.metrics strong {
  display: block;
  margin-top: 4px;
  font-size: clamp(18px, 2vw, 27px);
  color: #152952;
  overflow-wrap: anywhere;
  line-height: 1.3;
}
.metrics div:first-child strong {
  color: inherit;
}
.grid {
  overflow-x: auto;
  margin-bottom: 18px;
}
table {
  width: 100%;
  font-size: 14px;
  border-collapse: collapse;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
td,
th {
  padding: 12px 10px;
  text-align: right;
  border-bottom: 1px solid #edf0f5;
}
th {
  background: #f5f8ff;
  color: #53658c;
}
td:first-child,
th:first-child,
td:has(small) {
  text-align: left;
}
small {
  color: #75839d;
  display: block;
  margin-top: 6px;
  overflow-wrap: anywhere;
}
.empty {
  padding: 30px;
  text-align: center;
}
@media (max-width: 720px) {
  .metrics {
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .metrics div {
    padding: 11px;
  }
  .filters select {
    padding: 0 6px;
  }
}
</style>
