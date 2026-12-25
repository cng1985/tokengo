<script setup>
import { computed, inject, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  Layers,
  Menu,
  Users,
  ChartNoAxesColumn,
  FileText,
  CodeXml,
  LogOut,
  X,
} from "lucide-vue-next";
import "element-plus/dist/index.css";
import "./admin.css";
import Debug from "../../shared/Debug.vue";
import AdminUsage from "./AdminUsage.vue";
import Accounts from "./Accounts.vue";
defineProps({ me: Object });
defineEmits(["logout"]);
const { error, busy } = inject("app");
const route = useRoute(),
  router = useRouter();
const sections = [
  { id: "users", label: "用户管理", icon: Users },
  { id: "usage", label: "Token 统计", icon: ChartNoAxesColumn },
  { id: "logs", label: "操作日志", icon: FileText },
  { id: "debug", label: "请求调试", icon: CodeXml },
];
const current = computed(
  () => sections.find((s) => "#" + s.id === route.hash) ?? sections[0],
);
const collapsed = ref(false),
  target = ref(""),
  readiness = ref(null);
const narrow = window.matchMedia("(max-width: 800px)");
const drawer = ref(null),
  trigger = ref(null);
function toggle() {
  if (narrow.matches) {
    drawer.value.showModal();
  } else collapsed.value = !collapsed.value;
}
function close() {
  drawer.value?.close();
}
function go(id, user = "") {
  target.value = String(user);
  close();
  router.push({ hash: "#" + id });
}
watch(current, () => {
  error.value = "";
  close();
  window.scrollTo(0, 0);
});
async function check() {
  try {
    readiness.value = (
      await fetch("/health/ready", {
        cache: "no-store",
        signal: AbortSignal.timeout(5000),
      })
    ).ok;
  } catch {
    readiness.value = false;
  }
}
let timer;
onMounted(() => {
  check();
  timer = setInterval(check, 60000);
  narrow.addEventListener("change", close);
});
onUnmounted(() => {
  clearInterval(timer);
  narrow.removeEventListener("change", close);
});
</script>
<template>
  <div class="console" :class="{ collapsed }">
    <aside class="rail">
      <div class="brand"><Layers /><span>TokenGo</span></div>
      <div class="section-label">管理中心</div>
      <nav aria-label="管理导航">
        <button
          v-for="item in sections"
          :key="item.id"
          :aria-label="item.label"
          :title="item.label"
          :aria-current="current === item ? 'page' : undefined"
          @click="go(item.id)"
        >
          <component :is="item.icon" /><span>{{ item.label }}</span>
        </button>
      </nav>
      <div
        class="service"
        :class="{ offline: !readiness }"
        :title="readiness ? '服务正常' : '服务未就绪'"
      >
        <i /><span>{{
          readiness === null ? "检查中" : readiness ? "服务正常" : "服务未就绪"
        }}</span>
      </div>
    </aside>
    <dialog
      ref="drawer"
      class="drawer"
      aria-label="管理导航"
      @close="trigger.focus()"
      @click.self="close"
    >
      <div class="rail">
        <div class="brand">
          <Layers />TokenGo<button aria-label="关闭菜单" @click="close">
            <X />
          </button>
        </div>
        <div class="section-label">管理中心</div>
        <nav>
          <button
            v-for="item in sections"
            :key="item.id"
            :aria-current="current === item ? 'page' : undefined"
            @click="go(item.id)"
          >
            <component :is="item.icon" />{{ item.label }}
          </button>
        </nav>
      </div>
    </dialog>
    <div class="workspace">
      <div class="topbar">
        <button
          ref="trigger"
          class="menu-toggle"
          aria-label="切换菜单"
          @click="toggle"
        >
          <Menu />
        </button>
        <span class="crumb">管理中心 <span>/</span></span
        ><strong>{{ current.label }}</strong>
        <div class="profile">
          <span class="avatar">{{
            me.user.Email[0].toUpperCase()
          }}</span><span>{{ me.user.Email }}</span>
        </div>
        <button class="logout" :disabled="busy" @click="$emit('logout')">
          <LogOut />退出
        </button>
      </div>
      <main>
        <h1>{{ current.label }}</h1>
        <p v-if="error" role="alert">{{ error }}</p>
        <Accounts
          v-if="['users', 'logs'].includes(current.id)"
          :logs="current.id === 'logs'"
          @debug="go('debug', $event)"
        />
        <AdminUsage v-else-if="current.id === 'usage'" />
        <Debug v-else :target="target" />
      </main>
    </div>
  </div>
</template>
