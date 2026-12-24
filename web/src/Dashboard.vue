<script setup>
import { ref, inject, computed } from "vue";
import Chat from "./Chat.vue";
import Probe from "./Probe.vue";
import Usage from "../../shared/Usage.vue";
import {
  MessageSquare,
  BarChart3,
  Copy,
  Plus,
  Box,
  KeyRound,
  Code2,
} from "lucide-vue-next";
const props = defineProps(["me"]);
const { run, api, refresh, error, busy } = inject("app");
const probe = ref(null),
  chat = ref(null);
function openChat(alias) {
  probe.value = null;
  chat.value.select(alias);
  tab.value = 3;
}
const tab = ref(0),
  edit = ref(),
  key = ref(""),
  copied = ref(""),
  base = location.origin + "/v1";
function save() {
  run(async () => {
    await api("models", edit.value);
    edit.value = null;
    await refresh();
  });
}
function issue(scope = "inference") {
  if (
    scope === "project" &&
    !confirm(
      "该密钥可读写和删除上游项目资源、创建付费任务，覆盖你的全部模型。仅供可信服务使用。确认创建？",
    )
  )
    return;
  run(async () => {
    key.value = (await api("keys", { scope })).key;
    await refresh();
  });
}
function remove(kind, id) {
  if (
    confirm(
      kind === "keys"
        ? "撤销后，使用此密钥的应用将无法调用接口。确认撤销？"
        : "确定删除这个模型配置？",
    )
  )
    run(async () => {
      await api(kind + "/" + id, undefined, "DELETE");
      await refresh();
    });
}
async function copy(value) {
  try {
    await navigator.clipboard.writeText(value);
    copied.value = value;
    setTimeout(() => (copied.value = ""), 1800);
  } catch {
    error.value = "请手动复制，剪贴板需要 HTTPS";
  }
}
const sample = computed(
  () => `from openai import OpenAI
import os

client = OpenAI(base_url="${base}", api_key=os.environ["TOKENGO_KEY"])
response = client.chat.completions.create(
    model="${props.me.models[0]?.Alias || "你的模型别名"}",
    messages=[{"role": "user", "content": "你好"}]
)
print(response.choices[0].message.content)`,
);
</script>
<template>
  <h2>模型控制台</h2>
  <article v-if="tab < 3" class="address">
    <b>API 接入地址</b>
    <p>将客户端的 Base URL 设为下方地址，使用代理密钥和模型别名发起请求。</p>
    <div class="row">
      <code>{{ base }}</code><button class="primary" @click="copy(base)">
        <Copy />{{ copied === base ? "已复制" : "复制" }}
      </button>
    </div>
  </article>
  <nav class="dashboard-nav">
    <button
      v-for="(t, i) in [
        '模型配置',
        '代理密钥',
        '调用示例',
        'AI 对话',
        'Token 统计',
      ]"
      :class="{ on: tab === i }"
      @click="
        tab = i;
        error = '';
      "
    >
      <component :is="[Box, KeyRound, Code2, MessageSquare, BarChart3][i]" />{{
        t
      }}
    </button>
  </nav>
  <article v-if="tab === 0">
    <div class="row">
      <b>我的模型 · {{ me.models.length }}</b
      ><button class="primary" @click="edit = { Provider: 'OpenAI' }">
        <Plus />添加模型
      </button>
    </div>
    <p v-if="!me.models.length">
      还没有模型。添加服务商的模型名称和 API Key，即可配置代理。
    </p>
    <div class="line" v-for="m in me.models" :key="m.ID">
      <b>{{ m.Alias }}</b><span>{{ m.Provider }} · {{ m.Name }}</span
      ><button @click="probe = m">测试配置</button
      ><button @click="openChat(m.Alias)">对话</button
      ><button @click="edit = { ...m }">编辑</button
      ><button @click="remove('models', m.ID)">删除</button>
    </div>
  </article>
  <article v-else-if="tab === 1">
    <div class="row">
      <b>代理密钥 · {{ me.keys.length }}</b
      ><button class="primary" :disabled="busy" @click="issue()">
        <Plus />创建密钥
      </button>
    </div>
    <p>
      默认创建推理密钥，可调用你的全部模型。文件、批处理和实时连接等功能需要项目密钥。
    </p>
    <button :disabled="busy" @click="issue('project')">创建项目密钥</button>
    <div class="line" v-for="k in me.keys">
      <b
        >{{
          k.Label.startsWith("sk-tg-p-")
            ? "项目"
            : k.Label.startsWith("sk-tg-m-")
              ? "管理"
              : "推理"
        }}
        · {{ k.Label }}…</b
      ><span>{{ new Date(k.CreatedAt).toLocaleString() }}</span
      ><button @click="remove('keys', k.ID)">撤销</button>
    </div>
  </article>
  <article v-else-if="tab === 2">
    <div class="row">
      <b>Python · OpenAI SDK</b
      ><button @click="copy(sample)">
        <Copy />{{ copied === sample ? "已复制" : "复制代码" }}
      </button>
    </div>
    <p>安装 openai 包，将代理密钥保存到 TOKENGO_KEY 环境变量。</p>
    <pre>{{ sample }}</pre>
  </article>
  <Chat
    ref="chat"
    v-show="tab === 3"
    :models="me.models"
    @configure="
      tab = 0;
      edit = { Provider: 'OpenAI' };
    "
  />
  <Usage v-if="tab === 4" />
  <Probe v-if="probe" :model="probe" @close="probe = null" @chat="openChat" />
  <div class="overlay" v-if="edit || key">
    <article role="dialog">
      <form v-if="edit" @submit.prevent="save">
        <h2>{{ edit.ID ? "编辑" : "添加" }}模型</h2>
        <label
          >服务商<select v-model="edit.Provider" @change="edit.Key = ''">
            <option>OpenAI</option>
            <option>DeepSeek</option>
            <option>Qwen</option>
          </select></label
        >
        <label
          >上游模型名称<input
            required
            v-model.trim="edit.Name"
            :placeholder="
              {
                OpenAI: 'gpt-4o-mini',
                DeepSeek: 'deepseek-chat',
                Qwen: 'qwen-plus',
              }[edit.Provider]
            "
        /></label>
        <label
          >对外模型别名<input
            required
            v-model.trim="edit.Alias"
            placeholder="例如 my-chat"
        /></label>
        <label
          >上游 API Key<input
            type="password"
            autocomplete="off"
            v-model.trim="edit.Key"
            :required="
              !edit.ID ||
              me.models.find((m) => m.ID === edit.ID)?.Provider !==
                edit.Provider
            "
            :placeholder="
              edit.ID ? '同一服务商留空可保留原密钥' : '请输入服务商密钥'
            "
        /></label>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="row">
          <button
            type="button"
            @click="
              edit = null;
              error = '';
            "
          >
            取消</button
          ><button class="primary" :disabled="busy">保存</button>
        </div>
      </form>
      <template v-else
        ><h2>请保存代理密钥</h2>
        <p>仅展示一次，关闭后无法再次查看。</p>
        <code>{{ key }}</code>
        <div class="row">
          <button @click="copy(key)">
            {{ copied === key ? "已复制" : "复制密钥" }}</button><button
            class="primary"
            @click="key = ''"
          >
            完成
          </button>
        </div></template
      >
    </article>
  </div>
</template>
