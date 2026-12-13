import { createApp } from "vue";
import Antd, { ConfigProvider } from "ant-design-vue";
import App from "./App.vue";
import "ant-design-vue/dist/reset.css";
import "./styles.css";
import { h } from "vue";

const app = createApp({
  render: () =>
    h(
      ConfigProvider,
      {
        componentSize: "middle",
        theme: {
          token: {
            borderRadius: 2,
            fontSize: 13,
            controlHeight: 28,
            colorPrimary: "#1677ff",
          },
        },
      },
      { default: () => h(App) },
    ),
});

app.use(Antd).mount("#app");
