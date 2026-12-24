<script setup>
import Debug from "./Debug.vue";
import Usage from "../../shared/Usage.vue";
import {
  ElForm,
  ElTable,
  ElTableColumn,
  ElPagination,
  ElButton,
  ElInput,
} from "element-plus";
import "element-plus/dist/index.css";
import { inject, ref, onMounted } from "vue";
const { api, run, error } = inject("app");
const target = ref("");
const data = ref(),
  tab = ref(0),
  page = ref(1),
  q = ref("");
async function load() {
  data.value = await api(
    "admin/users?page=" + page.value + "&q=" + encodeURIComponent(q.value),
  );
}
function toggle(u) {
  if (
    confirm("确认" + (u.Disabled ? "启用" : "停用") + "账号 " + u.Email + "？")
  )
    run(async () => {
      await api("admin/users/" + u.ID, { Disabled: !u.Disabled });
      await load();
    });
}
onMounted(() =>
  load().catch((e) => {
    error.value = e.message;
  }),
);
</script>
<template>
  <h2>管理中心</h2>
  <nav>
    <button :class="{ on: tab === 0 }" @click="tab = 0">用户管理</button
    ><button
      :class="{ on: tab === 1 }"
      @click="
        tab = 1;
        run(load);
      "
    >
      操作日志
    </button>
    <button :class="{ on: tab === 2 }" @click="tab = 2">Token 统计</button>
    <button :class="{ on: tab === 3 }" @click="tab = 3">请求调试</button>
  </nav>
  <Debug v-if="tab === 3" :target="target" />
  <Usage
    v-if="tab === 2"
    admin
    v-slot="{ rows, labels, byKey, keyName, openKey }"
  >
    <el-table :data="rows">
      <el-table-column prop="user_id" label="用户 ID" width="88" />
      <el-table-column v-if="byKey" label="代理密钥" min-width="220">
        <template #default="{ row }">
          <el-button link type="primary" @click="openKey(row)">{{
            keyName(row)
          }}</el-button>
        </template>
      </el-table-column>
      <el-table-column v-else label="模型别名" min-width="160"
        ><template #default="{ row }"
          >{{ row.alias }} · {{ row.provider }}</template
        ></el-table-column
      >
      <el-table-column v-if="!byKey" label="来源" width="94"
        ><template #default="{ row }">{{
          labels[row.origin]
        }}</template></el-table-column
      >
      <el-table-column
        v-for="(label, prop) in {
          requests: '请求',
          failures: '失败',
          missing: '未报告',
          input: '输入',
          output: '输出',
          total: '总 Token',
        }"
        :key="prop"
        :prop="prop"
        :label="label"
        min-width="90"
        align="right"
      />
    </el-table>
  </Usage>
  <article v-if="data && tab === 0">
    <el-form
      class="row"
      @submit.prevent="
        page = 1;
        run(load);
      "
    >
      <el-input
        v-model="q"
        placeholder="搜索用户名或邮箱"
        clearable
      /><el-button native-type="submit" type="primary">查询</el-button>
    </el-form>
    <el-table :data="data.users"
      ><el-table-column prop="ID" label="ID" width="75" /><el-table-column
        prop="Email"
        label="账号"
        min-width="200"
      /><el-table-column label="角色"
        ><template #default="{ row }">{{
          row.Admin ? "管理员" : "用户"
        }}</template></el-table-column
      ><el-table-column label="状态"
        ><template #default="{ row }">{{
          row.Disabled ? "已停用" : "正常"
        }}</template></el-table-column
      ><el-table-column label="操作" fixed="right" width="116"
        ><template #default="{ row }">
          <el-button
            link
            type="primary"
            v-if="!row.Disabled"
            @click="
              target = String(row.ID);
              tab = 3;
            "
            >调试</el-button
          >
          <el-button
            link
            type="primary"
            v-if="!row.Admin"
            @click="toggle(row)"
            >{{ row.Disabled ? "启用" : "停用" }}</el-button
          ></template
        ></el-table-column
      ></el-table
    >
    <el-pagination
      v-model:current-page="page"
      :page-size="20"
      layout="prev,pager,next"
      :total="data.total"
      @current-change="run(load)"
    />
  </article>
  <article v-if="data && tab === 1">
    <p>最近 100 条操作</p>
    <el-table :data="data.events"
      ><el-table-column
        prop="UserID"
        label="操作人 ID"
        width="100"
      /><el-table-column
        prop="Action"
        label="操作"
        min-width="180"
      /><el-table-column label="时间" min-width="180"
        ><template #default="{ row }">{{
          new Date(row.CreatedAt).toLocaleString()
        }}</template></el-table-column
      ></el-table
    >
  </article>
</template>
