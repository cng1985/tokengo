<script setup>
import AccountActions from "./AccountActions.vue";
import { computed, inject, ref, watch } from "vue";
import {
  ElTable,
  ElTableColumn,
  ElPagination,
  ElButton,
  ElInput,
} from "element-plus";
import { Search, RefreshCw, Users, UserRoundCheck, Ban } from "lucide-vue-next";
const props = defineProps({ logs: Boolean });
defineEmits(["debug"]);
const { api, run, busy, error } = inject("app");
const data = ref(),
  loading = ref(false),
  page = ref(1),
  q = ref(""),
  status = ref(""),
  logSearch = ref("");
const events = computed(
  () =>
    data.value?.events.filter((r) =>
      (r.UserID + " " + r.Action)
        .toLowerCase()
        .includes(logSearch.value.trim().toLowerCase()),
    ) ?? [],
);
const stats = computed(() => {
  const s = data.value?.summary;
  return [
    [Users, "用户总数", s?.total],
    [UserRoundCheck, "正常用户", s ? s.total - s.disabled : null],
    [Ban, "已停用", s?.disabled],
  ];
});
let serial = 0,
  filters = { q: "", status: "" };
const date = new Intl.DateTimeFormat("sv-SE", {
  dateStyle: "short",
  timeStyle: "medium",
});
function stamp(v) {
  return date.format(new Date(v));
}
async function load(next = page.value) {
  const id = ++serial;
  loading.value = true;
  error.value = "";
  try {
    const result = await api(
      "admin/users?" + new URLSearchParams({ ...filters, page: next }),
    );
    if (id !== serial) return;
    if (next > 1 && !result.users.length)
      return await load(Math.max(1, Math.ceil(result.total / 20)));
    page.value = next;
    data.value = result;
  } catch (e) {
    if (id === serial) error.value = e.message;
  } finally {
    if (id === serial) loading.value = false;
  }
}
function apply() {
  filters = { q: q.value.trim(), status: status.value };
  load(1);
}
function reset() {
  q.value = "";
  status.value = "";
  apply();
}
function toggle(u) {
  if (
    !confirm("确认" + (u.Disabled ? "启用" : "停用") + "账号 " + u.Email + "？")
  )
    return;
  run(async () => {
    await api("admin/users/" + u.ID, { Disabled: !u.Disabled });
    await load();
  });
}
watch(
  () => props.logs,
  () => load(),
  { immediate: true },
);
</script>
<template>
  <template v-if="!logs">
    <section class="summary" aria-label="全站用户统计">
      <div class="metric" v-for="[icon, label, value] in stats" :key="label">
        <span><component :is="icon" /></span>
        <div>
          {{ label
          }}<strong>{{ value?.toLocaleString("zh-CN") ?? "—" }}</strong>
        </div>
      </div>
    </section>
    <article :aria-busy="loading">
      <div class="toolbar">
        <h2>用户列表</h2>
        <form @submit.prevent="apply">
          <el-input
            v-model="q"
            placeholder="搜索用户名或邮箱"
            aria-label="搜索用户名或邮箱"
            :prefix-icon="Search"
            clearable
            @clear="apply"
          />
          <select v-model="status" aria-label="用户状态" @change="apply">
            <option value="">全部状态</option>
            <option value="active">正常</option>
            <option value="disabled">已停用</option>
          </select>
          <el-button native-type="submit" type="primary">查询</el-button>
          <button
            type="button"
            class="reload"
            title="重置筛选并刷新"
            aria-label="重置筛选并刷新"
            @click="reset"
          >
            <RefreshCw />
          </button>
        </form>
      </div>
      <div class="compact-users">
        <p v-if="!data?.users.length">
          {{ loading ? "加载中…" : "暂无匹配用户" }}
        </p>
        <div class="compact-user" v-for="row in data?.users" :key="row.ID">
          <div class="compact-line">
            <b>{{ row.Email }}</b>
            <span class="state" :class="{ offline: row.Disabled }"
              ><i />{{ row.Disabled ? "已停用" : "正常" }}</span
            >
          </div>
          <div class="compact-line">
            <span>#{{ row.ID }} · {{ row.Admin ? "管理员" : "普通用户" }}</span>
            <div>
              <AccountActions
                :row="row"
                :locked="busy || loading"
                @debug="$emit('debug', $event)"
                @toggle="toggle"
              />
            </div>
          </div>
          <small>注册于 {{ stamp(row.CreatedAt) }}</small>
        </div>
      </div>
      <el-table
        class="account-table"
        :data="data?.users ?? []"
        :empty-text="loading ? '加载中…' : '暂无匹配用户'"
        row-key="ID"
      >
        <el-table-column prop="ID" label="ID" width="74" />
        <el-table-column label="账号" min-width="225" show-overflow-tooltip
          ><template #default="{ row }"
            ><div class="account">
              <span class="avatar" :class="'color' + (row.ID % 5)">{{
                row.Email[0].toUpperCase()
              }}</span>{{ row.Email }}
            </div></template
          ></el-table-column
        >
        <el-table-column label="角色" min-width="110"
          ><template #default="{ row }">{{
            row.Admin ? "管理员" : "普通用户"
          }}</template></el-table-column
        >
        <el-table-column label="状态" min-width="106"
          ><template #default="{ row }"
            ><span class="state" :class="{ offline: row.Disabled }"
              ><i />{{ row.Disabled ? "已停用" : "正常" }}</span
            ></template
          ></el-table-column
        >
        <el-table-column label="注册时间" min-width="185"
          ><template #default="{ row }">{{
            stamp(row.CreatedAt)
          }}</template></el-table-column
        >
        <el-table-column label="操作" fixed="right" width="136"
          ><template #default="{ row }">
            <AccountActions
              :row="row"
              :locked="busy || loading"
              @debug="$emit('debug', $event)"
              @toggle="toggle"
            /> </template
        ></el-table-column>
      </el-table>
      <div class="pager" v-if="data">
        <span>共 {{ data.total }} 条记录</span>
        <el-pagination
          background
          :current-page="page"
          :pager-count="5"
          :page-size="20"
          layout="prev,pager,next"
          :total="data.total"
          @current-change="load"
        />
      </div>
    </article>
  </template>
  <article v-else>
    <div class="toolbar">
      <h2>最近 100 条操作</h2>
      <form @submit.prevent="load()">
        <el-input
          v-model="logSearch"
          aria-label="搜索操作人 ID 或操作"
          placeholder="搜索操作人 ID 或操作"
          clearable
          :prefix-icon="Search"
        />
        <button class="reload" aria-label="刷新日志" title="刷新日志">
          <RefreshCw />
        </button>
      </form>
    </div>
    <el-table :data="events" :empty-text="loading ? '加载中…' : '暂无匹配记录'">
      <el-table-column prop="UserID" label="操作人 ID" width="110" />
      <el-table-column prop="Action" label="操作" min-width="240" />
      <el-table-column label="时间" min-width="190"
        ><template #default="{ row }">{{
          stamp(row.CreatedAt)
        }}</template></el-table-column
      >
    </el-table>
  </article>
</template>
