<script setup>
import Usage from "../../shared/Usage.vue";
import { ElTable, ElTableColumn, ElButton } from "element-plus";
</script>
<template>
  <Usage admin v-slot="{ rows, labels, byKey, keyName, openKey }">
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
</template>
