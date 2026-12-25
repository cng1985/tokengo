<script setup>
import { ElButton } from "element-plus";
defineProps({ row: Object, locked: Boolean });
defineEmits(["debug", "toggle"]);
</script>
<template>
  <el-button
    link
    type="primary"
    v-if="!row.Disabled"
    @click="$emit('debug', row.ID)"
    >调试</el-button
  >
  <el-button
    link
    :type="row.Disabled ? 'primary' : 'danger'"
    :disabled="locked"
    v-if="!row.Admin"
    @click="$emit('toggle', row)"
    >{{ row.Disabled ? "启用" : "停用" }}</el-button
  >
</template>
