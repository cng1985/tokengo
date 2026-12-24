<script setup>
import { computed, inject, ref } from "vue";
import {
  Boxes,
  Network,
  Link2,
  CircleHelp,
  Search,
  Plus,
  Pencil,
  Trash2,
  X,
  MessagesSquare,
  Cable,
} from "lucide-vue-next";
const props = defineProps({ catalog: Object, active: Array });
const emit = defineEmits(["probe", "chat"]);
const { run, api, refresh, busy, error } = inject("app");
const pages = {
  unified: {
    label: "统一模型",
    icon: Boxes,
    fields: ["统一模型", "编码", "上下文窗口", "连接"],
  },
  suppliers: {
    label: "模型供应商",
    icon: Network,
    fields: ["供应商", "类型", "API 地址", "连接"],
  },
  bindings: {
    label: "供应商模型",
    icon: Link2,
    fields: ["统一模型", "供应商", "上游模型编码", "优先级"],
  },
};
const tab = ref("unified"),
  query = ref(""),
  form = ref(null);
const page = computed(() => pages[tab.value]);
const model = (id) => props.catalog.unified.find((m) => m.ID === id);
const supplier = (id) => props.catalog.suppliers.find((s) => s.ID === id);
const linked = (id, field) =>
  props.catalog.bindings.filter((b) => b[field] === id);
const ready = (b) =>
  !b.Disabled &&
  !model(b.ModelID)?.Disabled &&
  !supplier(b.SupplierID)?.Disabled;
const isDefault = (b) => linked(b.ModelID, "ModelID").find(ready)?.ID === b.ID;
const cells = (r) => {
  if (tab.value === "unified")
    return [
      r.Title,
      r.Alias,
      r.WindowSize ? r.WindowSize.toLocaleString() + " tokens" : "未设置",
      linked(r.ID, "ModelID").length + " 个",
    ];
  if (tab.value === "suppliers")
    return [
      r.Label,
      r.Provider,
      props.catalog.providers[r.Provider],
      linked(r.ID, "SupplierID").length + " 个",
    ];
  return [
    model(r.ModelID)?.Title,
    supplier(r.SupplierID)?.Label,
    r.Name,
    r.Priority,
  ];
};
const rows = computed(() =>
  props.catalog[tab.value].filter((r) =>
    cells(r).join(" ").toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
);
function change(t) {
  tab.value = t;
  query.value = "";
  error.value = "";
}
function edit(row) {
  error.value = "";
  if (row) {
    form.value = { ...row };
    return;
  }
  const first =
    props.catalog.suppliers.length === 1 ? props.catalog.suppliers[0].ID : 0;
  form.value = {
    Disabled: false,
    Provider: "OpenAI",
    ModelID: 0,
    SupplierID: first,
    Priority: 100,
    Name: "",
    Alias: "",
    Key: "",
  };
  if (tab.value === "bindings" && props.catalog.unified.length === 1)
    chooseModel(props.catalog.unified[0].ID);
}
function chooseModel(id) {
  form.value.ModelID = id;
  form.value.Name = model(id)?.Alias || "";
}
function connect(row) {
  const isModel = tab.value === "unified";
  change("bindings");
  edit();
  if (isModel) chooseModel(row.ID);
  else form.value.SupplierID = row.ID;
}
function save() {
  const data = { ...form.value };
  if (tab.value === "unified") {
    data.Title = data.Title || data.Alias;
    data.WindowSize = Number(data.WindowSize || 0);
    if (data.SupplierID && !data.Name) data.Name = data.Alias;
  }
  if (tab.value === "suppliers") data.Label = data.Label || data.Provider;
  run(async () => {
    await api("catalog/" + tab.value, data);
    form.value = null;
    query.value = "";
    await refresh();
  });
}
function remove(row) {
  const count = linked(row.ID, "ModelID").length;
  const message =
    tab.value === "unified" && count
      ? "同时移除 " + count + " 条连接，供应商和密钥将保留。"
      : "";
  if (
    !confirm(
      "确认删除「" +
        (tab.value === "bindings" ? row.Name : cells(row)[0]) +
        "」？" +
        message,
    )
  )
    return;
  run(async () => {
    await api(tab.value + "/" + row.ID, undefined, "DELETE");
    await refresh();
  });
}
function test(b) {
  emit("probe", {
    Alias: model(b.ModelID).Alias,
    Provider: supplier(b.SupplierID).Label,
    Name: b.Name,
    BindingID: b.ID,
    Secondary: !isDefault(b),
  });
}
function close() {
  if (!busy.value) {
    form.value = null;
    error.value = "";
  }
}
</script>
<template>
  <article class="catalog">
    <div class="tip">
      <CircleHelp />添加统一模型和供应商，再关联实际调用的模型编码。三项均启用后即可对话和调用
      API。
    </div>
    <nav aria-label="模型配置分类">
      <button
        v-for="(p, k) in pages"
        :key="k"
        :class="{ selected: tab === k }"
        @click="change(k)"
      >
        <component :is="p.icon" />{{ p.label }}
        <small>{{ catalog[k].length }}</small>
      </button>
    </nav>
    <div class="tools">
      <div class="search">
        <Search /><input
          v-model="query"
          type="search"
          :placeholder="'搜索' + page.label"
          :aria-label="'搜索' + page.label"
        />
      </div>
      <button class="outline" :disabled="busy" @click="run(refresh)">
        刷新
      </button>
      <button class="add" :disabled="busy" @click="edit()">
        <Plus />添加{{ page.label }}
      </button>
    </div>
    <div class="grid">
      <table>
        <thead>
          <tr>
            <th v-for="field in page.fields">{{ field }}</th>
            <th>状态</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="tab + r.ID">
            <td
              v-for="(value, i) in cells(r)"
              :key="i"
              :data-label="page.fields[i]"
              :title="String(value)"
            >
              {{ value
              }}<small
                v-if="i === 0 && tab === 'bindings' && isDefault(r)"
                class="default"
                >当前</small
              >
            </td>
            <td data-label="状态">
              <span class="badge" :class="{ off: r.Disabled }">{{
                r.Disabled ? "已停用" : "已启用"
              }}</span>
              <small
                v-if="!r.Disabled && tab === 'bindings' && !ready(r)"
                class="warn"
                >关联项停用</small
              >
            </td>
            <td>
              <div class="actions">
                <button
                  v-if="tab === 'bindings'"
                  :disabled="!ready(r)"
                  @click="test(r)"
                >
                  测试连接
                </button>
                <template v-else>
                  <button
                    v-if="
                      tab === 'unified' && active.some((m) => m.ID === r.ID)
                    "
                    title="开始对话"
                    aria-label="开始对话"
                    @click="emit('chat', r.Alias)"
                  >
                    <MessagesSquare />
                  </button>
                  <button
                    title="添加连接"
                    aria-label="添加连接"
                    @click="connect(r)"
                  >
                    <Cable />
                  </button>
                </template>
                <button title="编辑" aria-label="编辑" @click="edit(r)">
                  <Pencil />
                </button>
                <button title="删除" aria-label="删除" @click="remove(r)">
                  <Trash2 />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <div v-if="!rows.length" class="empty">
        <template v-if="query">没有匹配的{{ page.label }}</template>
        <template v-else-if="tab === 'unified'"
          >暂无统一模型。可先<button
            @click="
              change('suppliers');
              edit();
            "
          >
            添加供应商</button
          >，再创建模型并直接连接。</template
        >
        <template v-else-if="tab === 'suppliers'"
          >添加一次供应商密钥，即可供多个模型共用。</template
        >
        <template v-else
          >暂无连接。选择一个统一模型和供应商即可建立连接。</template
        >
      </div>
    </div>
    <p v-if="tab === 'bindings'" class="hint">
      优先级数值越小越优先，相同时使用最早添加的可用连接。“测试连接”只测试当前行。
    </p>
    <div v-if="form" class="overlay" @keydown.esc="close">
      <article role="dialog" aria-modal="true" :aria-label="page.label">
        <form @submit.prevent="save">
          <div class="heading">
            <h2>{{ form.ID ? "编辑" : "添加" }}{{ page.label }}</h2>
            <button type="button" aria-label="关闭" @click="close">
              <X />
            </button>
          </div>
          <template v-if="tab === 'unified'">
            <label
              >统一模型编码<input
                v-model.trim="form.Alias"
                required
                maxlength="100"
                placeholder="对外调用的模型 ID"
            /></label>
            <label
              >显示名称<input
                v-model.trim="form.Title"
                maxlength="100"
                :placeholder="form.Alias || '默认使用统一模型编码'"
            /></label>
            <label
              >上下文窗口（tokens）<input
                type="number"
                min="0"
                max="1000000000"
                v-model.number="form.WindowSize"
                placeholder="未设置"
            /></label>
            <template v-if="!form.ID && catalog.suppliers.length">
              <label
                >同时连接供应商<select v-model="form.SupplierID">
                  <option :value="0">暂不连接</option>
                  <option v-for="v in catalog.suppliers" :value="v.ID">
                    {{ v.Label }}{{ v.Disabled ? "（已停用）" : "" }}
                  </option>
                </select></label
              >
              <label v-if="form.SupplierID"
                >上游模型编码<input
                  v-model.trim="form.Name"
                  maxlength="100"
                  :placeholder="form.Alias || '默认使用统一模型编码'"
              /></label>
            </template>
          </template>
          <template v-if="tab === 'suppliers'">
            <label
              >供应商类型<select
                v-model="form.Provider"
                :disabled="!!form.ID"
                @change="form.Key = ''"
              >
                <option v-for="(_, name) in catalog.providers" :value="name">
                  {{ name }}
                </option>
              </select></label
            >
            <div class="url">{{ catalog.providers[form.Provider] }}</div>
            <label
              >供应商名称<input
                v-model.trim="form.Label"
                maxlength="100"
                :placeholder="form.Provider"
            /></label>
            <label
              >上游 API Key<input
                type="password"
                autocomplete="new-password"
                v-model.trim="form.Key"
                :required="!form.ID"
                :placeholder="form.ID ? '留空保留原密钥' : '请输入服务商密钥'"
            /></label>
            <p v-if="form.ID" class="hint">
              更换密钥或停用供应商会影响其全部连接。
            </p>
          </template>
          <template v-if="tab === 'bindings'">
            <label
              >统一模型<select
                :value="form.ModelID"
                @change="chooseModel(Number($event.target.value))"
              >
                <option :value="0">请选择统一模型</option>
                <option v-for="m in catalog.unified" :value="m.ID">
                  {{ m.Title }} · {{ m.Alias }}
                </option>
              </select></label
            >
            <label
              >模型供应商<select v-model="form.SupplierID">
                <option :value="0">请选择供应商</option>
                <option v-for="s in catalog.suppliers" :value="s.ID">
                  {{ s.Label }}
                </option>
              </select></label
            >
            <label
              >上游模型编码<input
                required
                maxlength="100"
                v-model.trim="form.Name"
                placeholder="实际请求的模型名称"
            /></label>
            <label
              >优先级<input
                type="number"
                required
                min="0"
                max="9999"
                v-model.number="form.Priority"
            /></label>
            <p
              v-if="!catalog.unified.length || !catalog.suppliers.length"
              class="hint"
            >
              请先添加统一模型和模型供应商。
            </p>
          </template>
          <label class="check"
            ><input
              type="checkbox"
              v-model="form.Disabled"
              :true-value="false"
              :false-value="true"
            />启用{{ page.label }}</label
          >
          <p v-if="error" role="alert">{{ error }}</p>
          <div class="foot">
            <button class="outline" type="button" @click="close">取消</button
            ><button
              class="add"
              :disabled="
                busy ||
                (tab === 'bindings' && (!form.ModelID || !form.SupplierID))
              "
            >
              保存
            </button>
          </div>
        </form>
      </article>
    </div>
  </article>
</template>
<style scoped>
.catalog {
  --brand: #6154e9;
  font-size: 14px;
  padding: 22px;
}
.tip,
.tools,
.heading,
.foot,
.actions,
.search,
.check {
  display: flex;
  align-items: center;
  gap: 10px;
}
.tip {
  padding: 11px 14px;
  border-radius: 7px;
  background: #efefff;
  color: #253068;
}
.tip svg,
.actions svg,
nav svg,
.tools svg {
  width: 16px;
  height: 16px;
  flex: none;
}
.tip svg,
.selected {
  color: var(--brand);
}
nav {
  gap: 22px;
  margin: 22px 0 16px;
  overflow: auto;
}
nav button {
  font-size: 14px;
  color: #25304c;
  font-weight: 500;
  gap: 6px;
  padding-bottom: 12px;
}
nav .selected {
  border-color: var(--brand);
  font-weight: 600;
}
small {
  padding: 1px 5px;
  border-radius: 6px;
  background: #f6f8ff;
}
.search {
  border: 1px solid #dce2f1;
  border-radius: 8px;
  padding: 0 12px;
  color: #8490aa;
  margin-right: auto;
  width: min(100%, 320px);
  height: 40px;
}
.search input {
  border: 0;
  background: none;
  outline: none;
  color: #152042;
  width: 100%;
  min-width: 0;
}
.search:focus-within {
  border-color: var(--brand);
}
.outline,
.add {
  border-radius: 8px;
  font-weight: 600;
  height: 40px;
  padding: 0 15px;
}
.outline {
  border: 1px solid #dce2f1;
  color: #172342;
}
.add {
  background: var(--brand);
  color: white;
  box-shadow: 0 4px 9px #6254e92e;
}
.grid {
  overflow: auto;
  border-radius: 10px;
  border: 1px solid #dfe5f1;
  margin-top: 16px;
}
table {
  border-collapse: collapse;
  width: 100%;
  text-align: left;
  font-size: 14px;
  white-space: nowrap;
}
th,
td {
  padding: 12px;
  border-bottom: 1px solid #e8ecf4;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
}
th {
  background: #f7f9fd;
  font-size: 13px;
  color: #243252;
}
td:first-child {
  font-weight: 600;
  color: #101934;
}
tbody tr:last-child td {
  border: 0;
}
tbody tr:hover {
  background: #fafaff;
}
.badge,
.default {
  border-radius: 5px;
  background: #f1efff;
  color: var(--brand);
  padding: 3px 7px;
  font-size: 13px;
}
.default,
.warn {
  margin-left: 6px;
  font-size: 11px;
}
.warn,
.off {
  color: #74829d;
  background: #f0f3f9;
}
.actions {
  gap: 11px;
}
.actions button {
  color: #77839f;
  padding: 3px;
  font-size: 13px;
}
.actions button:hover,
.actions button:first-child {
  color: var(--brand);
}
.empty {
  text-align: center;
  padding: 36px 10px;
  color: #73819c;
}
.empty button {
  margin: 0 4px;
}
.hint,
.url {
  color: #77839f;
  font-size: 13px;
  margin: 12px 0 0;
  overflow-wrap: anywhere;
}
.overlay {
  z-index: 5;
}
.heading {
  justify-content: space-between;
}
.heading h2 {
  font-size: 20px;
  margin: 0;
}
form label {
  display: block;
  margin-top: 14px;
}
form label input,
form select {
  height: 40px;
  margin-top: 5px;
}
form label.check {
  display: flex;
}
.check input {
  width: 16px;
  height: 16px;
  margin: 0;
  accent-color: var(--brand);
}
.foot {
  justify-content: flex-end;
  margin-top: 20px;
}
@media (max-width: 650px) {
  .catalog {
    padding: 14px;
  }
  .tools {
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .search {
    width: 100%;
  }
  nav {
    gap: 14px;
  }
  nav button {
    font-size: 13px;
  }
  table,
  tbody,
  tr,
  td {
    display: block;
    white-space: normal;
    max-width: none;
  }
  thead {
    display: none;
  }
  tr {
    padding: 12px 14px;
  }
  tr + tr {
    border-top: 1px solid #dfe5f1;
  }
  td {
    border: 0;
    padding: 4px 0;
    overflow-wrap: anywhere;
  }
  td[data-label]::before {
    content: attr(data-label);
    display: inline-block;
    min-width: 88px;
    font-weight: 400;
    color: #71839a;
    font-size: 13px;
  }
  .actions {
    justify-content: flex-end;
    margin-top: 5px;
    gap: 14px;
  }
  .actions button {
    min-height: 32px;
    min-width: 32px;
  }
}
</style>
