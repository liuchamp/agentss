# agentssv1 — Go AI Agent

基于 [Eino](https://github.com/cloudwego/eino) v0.9.6 构建的 ReAct 模式 AI Agent 系统。

## 当前实现

- **ReAct Agent** — 基于 `model.ToolCallingChatModel` 的 ReAct 循环（Think → Act → Observe）
- **Eino Pregel Graph** — 可选的高阶实现，使用 `compose.Graph` + `ToolsNode` 构建的循环图
- **Eino ADK** — 可选的内置 `ChatModelAgent` 驱动
- **Tool 系统** — 基于 `tool.InvokableTool` 的注册、发现、执行
- **Memory 系统** — 基于 `[]*schema.Message` 的线程安全内存会话存储
- **HTTP Server** — Gin 框架 REST API + SSE 流式端点
- **Callbacks** — Eino 回调机制（OnStart/OnEnd/OnError）日志输出

## 开始使用

```bash
export OPENAI_API_KEY="your-api-key"

# HTTP 服务器
go run ./cmd/agent/

# CLI 示例
go run ./cmd/example/
```

## 项目结构

```
agentssv1/
├── cmd/
│   ├── agent/
│   │   └── main.go       # HTTP 服务器 (Gin + SSE)
│   └── example/
│       └── main.go        # CLI 示例
├── internal/
│   ├── agent/
│   │   ├── react_agent.go # ReAct 循环 (手写)
│   │   ├── graph.go       # ReAct 循环 (Eino Pregel Graph)
│   │   └── adk_agent.go   # ReAct 循环 (Eino ADK ChatModelAgent)
│   ├── callbacks/
│   │   └── handler.go     # 日志 Callback 处理器
│   ├── llm/
│   │   └── eino_client.go # OpenAI ChatModel 创建
│   ├── memory/
│   │   └── store.go       # 线程安全内存存储
│   └── tool/
│       └── registry.go    # Tool 注册中心 + 内置工具
├── docs/
│   └── plan.md            # 优化执行计划
├── ARCHITECTURE_REVIEW.md # 架构评审报告
├── go.mod
└── README.md
```

## API 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/health` | 健康检查 |
| POST | `/api/v1/chat` | 聊天（JSON 请求/响应） |
| GET | `/api/v1/chat/stream` | 聊天（SSE 流式） |

## 三种 Agent 实现对比

| 方式 | 文件 | 适用场景 |
|------|------|----------|
| 手写 ReAct 循环 | `react_agent.go` | 学习理解、简单定制 |
| Eino Pregel Graph | `graph.go` | 需要精确控制编排、流式原生支持 |
| Eino ADK ChatModelAgent | `adk_agent.go` | 生产推荐，内置 ReAct + 中断/恢复 + 可观测 |

## 添加新 Tool

```go
type MyTool struct{}

func (t *MyTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
    return &schema.ToolInfo{
        Name: "my_tool",
        Desc: "Description of my tool",
        ParamsOneOf: schema.NewParamsOneOfByParams(...),
    }, nil
}

func (t *MyTool) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
    // Tool execution logic
    return "result", nil
}
```

## License

Apache-2.0
