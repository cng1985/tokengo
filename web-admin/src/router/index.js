import { createRouter, createWebHistory } from "vue-router";
import Shell from "../../../shared/Shell.vue";
export default createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: "/:pathMatch(.*)*",
      component: Shell,
      props: { admin: import.meta.env.BASE_URL === "/admin/" },
    },
  ],
});
