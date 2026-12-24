<script setup>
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
const data = ref(),
  audit = ref(false),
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
    <button :class="{ on: !audit }" @click="audit = false">用户管理</button
    ><button
      :class="{ on: audit }"
      @click="
        audit = true;
        run(load);
      "
    >
      操作日志
    </button>
  </nav>
  <article v-if="data && !audit">
    <el-form
      class="row"
      @submit.prevent="
        page = 1;
        run(load);
      "
    >
      <el-input v-model="q" placeholder="搜索用户邮箱" clearable /><el-button
        native-type="submit"
        type="primary"
        >查询</el-button
      >
    </el-form>
    <el-table :data="data.users"
      ><el-table-column prop="ID" label="ID" width="75" /><el-table-column
        prop="Email"
        label="邮箱"
        min-width="200"
      /><el-table-column label="角色"
        ><template #default="{ row }">{{
          row.Admin ? "管理员" : "用户"
        }}</template></el-table-column
      ><el-table-column label="状态"
        ><template #default="{ row }">{{
          row.Disabled ? "已停用" : "正常"
        }}</template></el-table-column
      ><el-table-column label="操作" fixed="right"
        ><template #default="{ row }"
          ><el-button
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
  <article v-if="data && audit">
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
