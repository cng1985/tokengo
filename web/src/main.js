import { createApp, h } from "vue";
import { RouterView } from "vue-router";
import router from "./router/index.js";
import Dashboard from "./Dashboard.vue";
createApp({ render: () => h(RouterView) })
  .use(router)
  .component("Dashboard", Dashboard)
  .mount("#app");
