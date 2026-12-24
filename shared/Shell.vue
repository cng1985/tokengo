<script setup>
import { ref, provide, onMounted } from "vue";
import {
  Mail,
  LockKeyhole,
  Eye,
  EyeOff,
  Layers,
  LogOut,
  ArrowRight,
} from "lucide-vue-next";
import "./style.css";
const props = defineProps({ admin: Boolean });
const store = props.admin ? "admin-session" : "user-session";
const register = ref(false),
  email = ref(""),
  password = ref(""),
  show = ref(false),
  me = ref(),
  error = ref(""),
  busy = ref(false);
async function api(path, body, method = body ? "POST" : "GET") {
  const res = await fetch("/api/" + path, {
    method,
    headers: {
      Authorization: "Bearer " + (sessionStorage.getItem(store) || ""),
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
  });
  if (res.status === 401) {
    sessionStorage.removeItem(store);
    me.value = null;
  }
  const data = await res.json();
  if (!res.ok) throw Error(data.error.message);
  return data;
}
async function refresh() {
  const data = await api("me");
  if (props.admin && !data.user.Admin) throw Error("需要管理员权限");
  me.value = data;
}
async function run(fn) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await fn();
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
function submit() {
  run(async () => {
    const data = await api(register.value ? "register" : "login", {
      email: email.value,
      password: password.value,
      admin: props.admin,
    });
    sessionStorage.setItem(store, data.token);
    password.value = "";
    show.value = false;
    register.value = false;
    await refresh();
  });
}
async function logout() {
  try {
    await api("logout", {});
  } finally {
    sessionStorage.removeItem(store);
    me.value = null;
    error.value = "";
  }
}
provide("app", { api, refresh, run, busy, error });
onMounted(() => {
  if (sessionStorage.getItem(store)) run(refresh);
});
</script>
<template>
  <div v-if="!me" class="login">
    <section class="visual">
      <div class="logo"><Layers /> TokenGo</div>
      <div class="pitch">
        <h1>{{ admin ? "TokenGo 管理中心" : "一个接口，连接多种模型" }}</h1>
        <p>
          {{
            admin
              ? "统一管理平台用户，查看关键操作记录。"
              : "通过 OpenAI 兼容接口，轻松接入和切换大模型。"
          }}
        </p>
        <img src="./network.png" alt="" />
      </div>
    </section>
    <section class="entry">
      <form @submit.prevent="submit">
        <h2 v-if="admin">管理员登录</h2>
        <nav v-else>
          <button
            type="button"
            v-for="(t, i) in ['登录', '注册']"
            :class="{ on: register === !!i }"
            @click="
              register = !!i;
              error = '';
            "
          >
            {{ t }}
          </button>
        </nav>
        <label
          >邮箱地址
          <div class="field">
            <Mail /><input
              v-model.trim="email"
              required
              type="email"
              autocomplete="email"
              placeholder="请输入邮箱地址"
            /></div
        ></label>
        <label
          >密码
          <div class="field">
            <LockKeyhole /><input
              v-model="password"
              required
              minlength="8"
              maxlength="72"
              :type="show ? 'text' : 'password'"
              :autocomplete="register ? 'new-password' : 'current-password'"
              :placeholder="register ? '请设置至少 8 位密码' : '请输入密码'"
            /><button
              type="button"
              @click="show = !show"
              :aria-label="show ? '隐藏密码' : '显示密码'"
            >
              <EyeOff v-if="show" /><Eye v-else />
            </button></div
        ></label>
        <p role="alert" v-if="error">{{ error }}</p>
        <button class="primary wide" :disabled="busy">
          {{ busy ? "请稍候…" : register ? "创建账号" : "登录" }}<ArrowRight />
        </button>
        <div v-if="!admin" class="switch">
          {{ register ? "已有账号？" : "还没有账号？"
          }}<button
            type="button"
            @click="
              register = !register;
              error = '';
            "
          >
            {{ register ? "立即登录" : "立即注册" }}
          </button>
        </div>
      </form>
      <a class="link" :href="admin ? '/' : '/admin/'"
        >{{ admin ? "返回用户端" : "管理员登录" }} ↗</a
      >
    </section>
  </div>
  <template v-else>
    <header>
      <div class="logo"><Layers /> TokenGo</div>
      <span>{{ me.user.Email }}</span
      ><button @click="run(logout)"><LogOut />退出</button>
    </header>
    <main>
      <p v-if="error" role="alert">{{ error }}</p>
      <Dashboard :me="me" />
    </main>
  </template>
</template>
