# agentssv1 — Go AI Agent

基于 [Eino](https://github.com/cloudwego/eino) v0.9.6 构建的 ReAct 模式 AI Agent 系统。

## 特性

- **三种 Agent 实现** — 手写 ReAct 循环、Eino Pregel Graph、Eino ADK ChatModelAgent
- **真实 SSE 流式** — 基于 `ChatModel.Stream` 的逐 token 流式输出
- **Tool 系统** — 注册、发现、执行全流程
- **会话记忆** — 线程安全的内存会话存储，跨轮对话持久化
- **Callback 可观测** — OnStart/OnEnd/OnError 日志，含 sessionID 关联
- **HTTP Server** — Gin 框架，REST API + SSE 端点，30s/60s 超时控制
- **工程化** — Taskfile + Docker + GitHub Actions CI + golangci-lint

## 快速开始

### 前置条件

- Go 1.21+
- OpenAI API Key（设置环境变量）

```bash
export OPENAI_API_KEY="your-api-key"

# HTTP 服务器
go run ./cmd/agent/

# CLI 示例
go run ./cmd/example/
```

### 使用 Docker

```bash
docker build -t agentssv1 .
docker run --rm -p 8080:8080 -e OPENAI_API_KEY="$OPENAI_API_KEY" agentssv1
```

## 项目结构

```
agentssv1/
├── cmd/
│   ├── agent/
│   │   └── main.go           # HTTP 服务器 (Gin + SSE)
│   └── example/
│       └── main.go            # CLI 示例
├── internal/
│   ├── agent/
│   │   ├── react_agent.go     # 手写 ReAct 循环 (主实现)
│   │   ├── react_agent_test.go# 单元测试 (10 个)
│   │   ├── graph.go           # Eino Pregel Graph 实现
│   │   ├── graph_test.go      # Graph 编译测试
│   │   └── adk_agent.go       # Eino ADK ChatModelAgent 封装
│   ├── callbacks/
│   │   └── handler.go         # 日志 Callback 处理器 (含 sessionID)
│   ├── llm/
│   │   └── eino_client.go     # OpenAI ChatModel 工厂
│   ├── memory/
│   │   ├── store.go           # 线程安全内存会话存储
│   │   └── store_test.go      # 并发/序列化/隔离测试
│   └── tool/
│       ├── registry.go        # Tool 注册中心 + 2 个内置工具
│       └── registry_test.go   # 注册/查找/执行测试
├── docs/
│   └── plan.md                # 优化执行计划
├── .github/workflows/
│   └── ci.yml                 # GitHub Actions 流水线
├── Dockerfile                 # 多阶段构建
├── Taskfile.yml               # CI/CD 自动化
├── .golangci.yml              # Linter 配置
├── ARCHITECTURE_REVIEW.md     # 架构评审报告
├── reviews.md                 # 详细评审报告 (问题追踪)
├── go.mod / go.sum
└── README.md
```

## API 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/health` | 健康检查 |
| POST | `/api/v1/chat` | 聊天（JSON 请求/响应，30s 超时） |
| GET | `/api/v1/chat/stream` | 聊天（SSE 流式，60s 超时） |

### 请求示例

```bash
# JSON 聊天
curl -X POST http://localhost:8080/api/v1/chat \
  -H "Content-Type: application/json" \
  -d '{"message":"What is Go?","session_id":"demo-1"}'

# SSE 流式聊天
curl -N http://localhost:8080/api/v1/chat/stream?message=Hello\&session_id=demo-1
```

## 三种 Agent 实现对比

| 方式 | 文件 | 适用场景 |
|------|------|----------|
| 手写 ReAct 循环 | `react_agent.go` | 学习理解、简单定制 |
| Eino Pregel Graph | `graph.go` | 需要精确控制编排、流式原生支持 |
| Eino ADK ChatModelAgent | `adk_agent.go` | 生产推荐，内置 ReAct + 中断/恢复 + 可观测 |

## 工程化

```bash
# 安装 task (https://taskfile.dev)
go install github.com/go-task/task/v3/cmd/task@latest

# 完整 CI 流水线
task ci

# 本地预提交检查
task check

# 仅运行测试
task test

# 构建 Docker 镜像
task docker:build
```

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
