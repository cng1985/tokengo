import vue from "@vitejs/plugin-vue";
export default {
  plugins: [vue()],
  resolve: { dedupe: ["vue", "lucide-vue-next"] },
  base: "/admin/",
};
