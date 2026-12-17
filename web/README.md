# BMCTool Web UI

Vue 3 + TypeScript + Vite。构建产物输出到 `../internal/webui/dist`，由 Go `embed` 托管。

```bash
npm install
npm run dev      # http://127.0.0.1:5173 ，API 代理到 :8080
npm run build    # 写入 internal/webui/dist
```

先启动后端：`go run ./cmd/bmctool serve`
