import { createApp } from "vue";
import Shell from "../../shared/Shell.vue";
import Dashboard from "./Dashboard.vue";
createApp(Shell, { admin: import.meta.env.BASE_URL === "/admin/" })
  .component("Dashboard", Dashboard)
  .mount("#app");
