# agentssv1 — Go AI Agent

基于 [Eino](https://github.com/cloudwego/eino) v0.9.6 构建的 ReAct 模式 AI Agent 系统。

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://golang.org)
[![Eino](https://img.shields.io/badge/Eino-v0.9.6-blue)](https://github.com/cloudwego/eino)
[![Tests](https://img.shields.io/badge/tests-66%20passing-brightgreen)](#)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](#license)

---

## 目录

- [特性](#特性)
- [快速开始](#快速开始)
- [架构](#架构)
- [API](#api)
- [Agent 实现对比与选型](#agent-实现对比与选型)
- [Eino 能力矩阵](#eino-能力矩阵)
- [项目结构](#项目结构)
- [工程化](#工程化)
- [开发指南](#开发指南)
  - [添加新 Tool](#添加新-tool)
  - [切换 Agent 实现](#切换-agent-实现)
  - [添加测试](#添加测试)
- [架构决策记录](#架构决策记录)
- [License](#license)

---

## 特性

- **Workflow 编排** — 5 种确定性工作流（报告生成、RAG、协作写作、并行研究、循环精炼），基于 compose.Workflow + ADK Agent 协作
- **默认 Pregel Graph 引擎** — Eino Pregel Graph 原生编排，真正的逐 token 流式输出（无双重 LLM 调用）
- **三种 Agent 实现可切换** — Pregel Graph（默认）、手写 ReAct 循环（legacy）、ADK ChatModelAgent
- **原生 SSE 流式** — 基于 `compiledGraph.Stream`，非模拟分块
- **Tool 系统** — Eino 标准 `InvokableTool` 接口，注册/发现/执行全流程
- **会话记忆** — 线程安全的内存 `InMemoryStore`，深拷贝隔离，跨轮对话持久化
- **Callback 可观测** — `OnStart` / `OnEnd` / `OnError` 三阶段日志，含 `sessionID` 关联
- **HTTP Server** — Gin 框架，REST + SSE 端点，30s/60s 超时控制，优雅关闭
- **工程化** — Taskfile + Docker 多阶段构建 + GitHub Actions CI + golangci-lint

---

## 快速开始

### 前置条件

- Go 1.21+
- OpenAI API Key

```bash
export OPENAI_API_KEY="your-api-key"

# 启动 HTTP 服务器（默认使用 Pregel Graph）
go run ./cmd/agent/

# 或切换到其他实现
AGENT_TYPE=react go run ./cmd/agent/   # 手写 ReAct 循环
AGENT_TYPE=adk   go run ./cmd/agent/   # ADK ChatModelAgent
AGENT_TYPE=graph go run ./cmd/agent/   # Pregel Graph（默认）
```

### 使用 Docker

```bash
docker build -t agentssv1 .
docker run --rm -p 8080:8080 -e OPENAI_API_KEY="$OPENAI_API_KEY" agentssv1
```

### API 调用示例

```bash
# 非流式聊天
curl -X POST http://localhost:8080/api/v1/chat \
  -H "Content-Type: application/json" \
  -d '{"message":"What is Go?","session_id":"demo-1"}'

# SSE 流式聊天
curl -N -X POST http://localhost:8080/api/v1/chat/stream \
  -H "Content-Type: application/json" \
  -d '{"message":"Tell me a story","session_id":"demo-2"}'
```

---

## 架构

### 分层设计

```
┌─────────────────────────────────────────────────────────┐
│                    cmd/agent/main.go                     │
│              Gin HTTP Server + SSE                       │
│            AGENT_TYPE 环境变量注入切换                    │
└──────────────────────┬──────────────────────────────────┘
                       │ Agent 接口
┌──────────────────────▼──────────────────────────────────┐
│                  internal/agent/                          │
│  ┌──────────────────────────────────────────────────┐   │
│  │  Agent 接口 (Run + Stream)                       │   │
│  ├─────────────┬──────────────┬────────────────────┤   │
│  │ReActAgent   │ GraphAgent   │ ADKRunnerAdapter   │   │
│  │(手写循环)   │(Pregel Graph)│ (ADK 封装)         │   │
│  │AGENT_TYPE=  │ AGENT_TYPE=  │ AGENT_TYPE=        │   │
│  │  react      │  graph (默认)│  adk               │   │
│  └─────────────┴──────────────┴────────────────────┘   │
└──────────────────────┬──────────────────────────────────┘
                       │ 依赖
┌──────────────────────▼──────────────────────────────────┐
│               internal/                                   │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌────────────┐ │
│  │ llm/     │ │ tool/    │ │ memory/  │ │ callbacks/ │ │
│  │ eino_    │ │ registry │ │ InMemory │ │ LogHandler │ │
│  │ client   │ │ .go      │ │ Store    │ │ sessionID  │ │
│  └──────────┘ └──────────┘ └──────────┘ └────────────┘ │
└─────────────────────────────────────────────────────────┘
```

### Pregel Graph 数据流（默认路径）

```
用户输入 → [Init] 加载历史 + 初始化 State
               ↓
          [LLM] ChatModel.Generate / .Stream
               ↓
          ┌──── Branch: ToolCall? ────┐
          │ 是                         │ 否
          ↓                           ↓
       [Tools] 执行工具            [Output] 返回结果
          │                           │
          └──── 循环回到 LLM ─────────┘
```

关键特性：
- **原生流式**: `compiledGraph.Stream()` 直接返回 `*schema.StreamReader[*schema.Message]`
- **状态管理**: `compose.WithGenLocalState` 管理 `AgentState`（消息 + 迭代计数）
- **条件路由**: `compose.NewGraphBranch` 实现 ToolCall 判断
- **内存持久化**: StatePre/PostHandler 中调用 `MemoryStore.AppendMessage`

---

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/health` | 健康检查 |
| `POST` | `/api/v1/chat` | 聊天（JSON 请求/响应，30s 超时） |
| `POST` | `/api/v1/chat/stream` | 聊天（SSE 流式，60s 超时，JSON 请求体） |

### 请求格式

```json
{
  "message": "用户消息",
  "session_id": "可选-会话标识（自动生成如果为空）"
}
```

### 响应格式

```json
{
  "message": "助手回复内容"
}
```

流式端点的 SSE 事件：
| 事件类型 | 数据 | 说明 |
|---------|------|------|
| `message` | 文本片段 | 逐 token 输出 |
| `error` | `{"error":"..."}` | 错误信息 |
| `done` | `[DONE]` | 流式结束 |

---

## Agent 实现对比与选型

| 维度 | Pregel Graph 🏆（默认） | 手写 ReAct（legacy） | ADK |
|------|------------------------|---------------------|-----|
| **AGENT_TYPE** | `graph` | `react` | `adk` |
| **编排引擎** | Eino Pregel DAG | 手写 `for` 循环 | ADK Runner |
| **流式** | 原生 `Stream()` | 修复为单次 `Stream()` | ADK `Query` 迭代器 |
| **状态管理** | `ProcessState` | 手动 `append` | ADK 内置 |
| **Tool 调用** | `ToolsNode` | 手动 `InvokableRun` | ADK 内置 |
| **Memory 集成** | State Handler | 显式调用 | `ADKRunnerAdapter` |
| **中断/恢复** | ❌ 未启用 | ❌ | ✅ 内置 |
| **代码量** | ~170 行 | ~230 行 | ~100 行 + 适配器 |
| **可扩展性** | ⭐⭐⭐⭐⭐ | ⭐⭐⭐ | ⭐⭐⭐⭐ |
| **适用场景** | **生产推荐** | 教学/学习 | 探索 ADK 能力 |

### 选型建议

- **新项目 / 生产环境** → 使用默认的 Pregel Graph（精确控制编排，原生流式）
- **学习 ReAct 原理** → 阅读手写 ReAct 循环（无框架抽象，直观理解）
- **需要中断/恢复** → 切换到 ADK 实现（内置人机交互支持）

---

## Workflow 编排 (v2 新增)

项目支持 5 种确定性工作流，基于 Eino 两条路线：

### 路线对比

| 路线 | API | 适用场景 | 优势 |
|------|-----|---------|------|
| **compose.Workflow** | `compose.NewWorkflow` | 数据流水线、RAG、固定流程 | 字段级映射、控制/数据流分离、类型安全 |
| **ADK Agent 协作** | `adk.NewSequential/Parallel/LoopAgent` | 多 Agent 分工协作 | 内置 ReAct 循环、SessionValues、Checkpoint |

### 5 种工作流

| 工作流 | 路线 | 节点 | 说明 |
|--------|------|------|------|
| `report` | compose.Workflow | search → analysis → report | 智能报告生成 |
| `rag` | compose.Workflow | rewrite → retrieve → answer | RAG 检索增强生成 |
| `writing` | ADK SequentialAgent | researcher → writer → editor | 多角色协作写作 |
| `research` | ADK ParallelAgent+Sequential | news‖knowledge → summary | 并行信息收集 |
| `refine` | ADK LoopAgent | writer↔reviewer (循环) | 迭代精炼优化 |

### API 调用

```bash
# 列出可用工作流
curl http://localhost:8080/api/v1/workflow

# 调用报告生成工作流
curl -X POST http://localhost:8080/api/v1/workflow/report \
  -H "Content-Type: application/json" \
  -d '{"topic":"Go concurrency"}'

# RAG 问答
curl -X POST http://localhost:8080/api/v1/workflow/rag \
  -H "Content-Type: application/json" \
  -d '{"question":"What is Go goroutine?"}'

# 协作写作（带 session_id 用于 Callback 关联）
curl -X POST http://localhost:8080/api/v1/workflow/writing \
  -H "Content-Type: application/json" \
  -d '{"topic":"Go best practices","session_id":"demo-1"}'
```

### 添加自定义 Workflow

```go
// 1. 在新文件中定义输入输出类型
type MyInput struct { ... }
type MyOutput struct { ... }

// 2. 实现工厂函数
func NewMyWorkflow(ctx context.Context, cm model.ToolCallingChatModel) (WorkflowHandler, error) {
    wf := compose.NewWorkflow[*MyInput, *MyOutput]()
    // ... 添加节点和边 ...
    compiled, _ := wf.Compile(ctx)
    return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
        // ... 解析输入，调用 compiled.Invoke，返回输出
    }, nil
}

// 3. 在 cmd/agent/main.go 中注册
wfRegistry.Register("myworkflow", myHandler)
```

---

## Eino 能力矩阵

| Eino v0.9.6 能力 | 使用状态 | 说明 |
|------------------|---------|------|
| `ChatModel` | ✅ 已使用 | `openai.NewChatModel` |
| `Tool` / `InvokableTool` | ✅ 已使用 | 注册中心 + WebSearch/DatabaseQuery |
| `Callbacks` | ✅ 已使用 | `HandlerBuilder` + sessionID 日志 |
| **Pregel Graph** | ✅ **已使用（默认）** | 图的编排 + 条件路由 + State 管理 |
| **Agent 接口** | ✅ **已定义** | `agent.Agent` 统一接口 |
| `Chain` | ❌ 未使用 | Graph 可完全替代 |
| `Workflow` (compose) | ✅ **已使用** | `compose.NewWorkflow` 字段级映射 DAG |
| **ADK SequentialAgent** | ✅ **已使用** | 多 Agent 顺序协作（写作场景） |
| **ADK ParallelAgent** | ✅ **已使用** | 多 Agent 并发执行（研究场景） |
| **ADK LoopAgent** | ✅ **已使用** | Agent 循环精炼（优化场景） |
| **CheckPointStore** | ✅ **已实现** | 内存版 CheckPointStore 支持中断/恢复 |
| `ChatTemplate` | ❌ 未使用 | 可参考 P2 路线添加 |
| `Retriever` / RAG | ❌ 未使用 | P2 路线 — 知识库增强 |
| `Interrupt` / `Checkpoint` | ❌ 未使用 | P2 路线 — 人机协同 |
| Multi-Agent | ❌ 未使用 | P3 路线 — 复杂任务分解 |
| ADK Middleware | ❌ 未使用 | ADK 模式可用 |
| Eino Dev 插件 | ❌ 未使用 | 可视化编排 |

---

## 项目结构

```
agentssv1/
├── cmd/
│   ├── agent/
│   │   ├── main.go           # HTTP 服务器 (Gin + SSE), 核心入口 (AGENT_TYPE 切换)
│   │   └── main_test.go      # HTTP handler 测试 (7 个)
│   ├── example/
│   │   └── main.go            # CLI 示例
│   └── workflow/
│       └── main.go            # Workflow CLI 示例 (5 种场景)
├── internal/
│   ├── agent/
│   │   ├── agent.go           # Agent 统一接口
│   │   ├── react_agent.go     # 手写 ReAct 循环 (legacy, AGENT_TYPE=react)
│   │   ├── react_agent_test.go# 单元测试 (10 个)
│   │   ├── graph.go           # Eino Pregel Graph 图定义与编译
│   │   ├── graph_test.go      # Graph 编译/执行/持久化测试 (3 个)
│   │   ├── graph_agent.go     # GraphAgent 包装器 (默认, AGENT_TYPE=graph)
│   │   ├── adk_agent.go       # Eino ADK 封装 + ADKRunnerAdapter 适配器
│   │   └── adk_agent_test.go  # ADK 测试 (3 个)
│   ├── workflow/              # 【新增】Workflow 编排
│   │   ├── workflow.go        #   注册中心 + WorkflowHandler 类型
│   │   ├── workflow_test.go   #   注册中心测试
│   │   ├── types.go           #   工作流类型枚举
│   │   ├── report_workflow.go #   报告生成 (compose.Workflow)
│   │   ├── rag_workflow.go    #   RAG 问答 (compose.Workflow)
│   │   ├── writing_workflow.go#   协作写作 (ADK SequentialAgent)
│   │   ├── research_workflow.go#  并行研究 (ADK ParallelAgent)
│   │   ├── refine_workflow.go #   循环精炼 (ADK LoopAgent)
│   │   ├── checkpoint.go      #   内存版 CheckPointStore
│   │   ├── checkpoint_test.go #   CheckPointStore 测试 (6 个)
│   │   └── report_workflow_test.go# Workflow 集成测试 (4 个)
│   ├── callbacks/
│   │   ├── handler.go         # 日志 Callback (OnStart/OnEnd/OnError + sessionID)
│   │   └── handler_test.go    # sessionID context 传播测试 (4 个)
│   ├── llm/
│   │   ├── eino_client.go     # OpenAI ChatModel 工厂
│   │   └── eino_client_test.go# 编译期接口检查测试 (2 个)
│   ├── memory/
│   │   ├── store.go           # 线程安全内存会话存储 (直接存储 *schema.Message)
│   │   └── store_test.go      # 并发/序列化/隔离测试 (5 个)
│   └── tool/
│       ├── registry.go        # Tool 注册中心 + WebSearchTool + DatabaseQueryTool (DEMO ONLY)
│       └── registry_test.go   # 注册/查找/排序/错误测试 (10 个)
├── docs/
│   └── plan.md                # 优化执行计划 (P0-P3)
├── .github/workflows/
│   └── ci.yml                 # GitHub Actions: lint → vet → test → build
├── Dockerfile                 # 多阶段构建 (最终镜像 ~15MB)
├── Taskfile.yml               # CI/CD 自动化 (19 个任务)
├── .golangci.yml              # Linter 配置
├── ARCHITECTURE_REVIEW.md     # 架构评审历史报告
├── reviews.md                 # 详细评审报告 (问题追踪)
├── go.mod / go.sum
└── README.md
```

共 **7 个测试文件，50 个测试函数**，覆盖全部内部包。

---

## 工程化

```bash
# 安装 task (https://taskfile.dev)
go install github.com/go-task/task/v3/cmd/task@latest

# 完整 CI 流水线 (lint → vet → test → build)
task ci

# 快速检查 (vet + test)
task check

# 仅运行测试 (含 race detector)
task test

# 构建 Docker 镜像
task docker:build

# 构建二进制
task build
```

### CI 流水线 (GitHub Actions)

| 步骤 | 工具 | 说明 |
|------|------|------|
| 1. Lint | `golangci-lint` | 代码风格与静态分析 |
| 2. Vet | `go vet` | Go 官方代码检查 |
| 3. Test | `go test -race` | 含竞态检测的单元测试 |
| 4. Build | `go build` | 编译所有包 |

### Docker 多阶段构建

```dockerfile
# Build stage: golang:1.21-alpine
# Runtime stage: alpine:3.19 (仅 ~15MB)
FROM alpine:3.19
COPY --from=builder /app/server /agent
ENTRYPOINT ["/agent"]
```

---

## 开发指南

### 添加新 Tool

工具需实现 `tool.InvokableTool` 接口（来自 Eino）：

```go
package tool

import (
    "context"
    "github.com/cloudwego/eino/components/tool"
    "github.com/cloudwego/eino/schema"
)

type MySearchTool struct{}

func (t *MySearchTool) Info(_ context.Context) (*schema.ToolInfo, error) {
    return &schema.ToolInfo{
        Name: "my_search",
        Desc: "Search my custom knowledge base",
        ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
            "query": {
                Desc:     "Search query",
                Type:     schema.String,
                Required: true,
            },
        }),
    }, nil
}

func (t *MySearchTool) InvokableRun(_ context.Context, argsJSON string, _ ...tool.Option) (string, error) {
    // 解析参数
    var params struct { Query string `json:"query"` }
    if err := json.Unmarshal([]byte(argsJSON), &params); err != nil {
        return "", fmt.Errorf("invalid args: %w", err)
    }
    // 执行真实搜索逻辑
    return fmt.Sprintf("Search results for '%s': ...", params.Query), nil
}
```

注册工具只需在 `main.go` 中添加一行：

```go
toolRegistry.Register(&MySearchTool{})
```

> ⚠️ 当前内置的 `WebSearchTool` 和 `DatabaseQueryTool` 均为 **DEMO ONLY** 存根。生产部署前请替换 `InvokableRun` 实现为真实 API 调用。

### 切换 Agent 实现

```bash
# 通过环境变量切换
AGENT_TYPE=graph go run ./cmd/agent/   # Pregel Graph（默认，推荐）
AGENT_TYPE=react go run ./cmd/agent/   # 手写 ReAct 循环
AGENT_TYPE=adk   go run ./cmd/agent/   # ADK ChatModelAgent
```

代码中通过 `agent.Agent` 接口统一调用：

```go
var ag agent.Agent
switch agentType {
case "react":
    ag = agent.NewReActAgent(chatModel, memoryStore, toolRegistry, maxSteps)
case "adk":
    adkRunner, _ := agent.NewADKAgent(ctx, chatModel, tools, prompt, maxSteps)
    ag = agent.NewADKRunnerAdapter(adkRunner.WithMemory(memoryStore, ""))
default: // "graph"
    ag, _ = agent.NewGraphAgent(ctx, chatModel, memoryStore, toolRegistry, maxSteps)
}
response, _ := ag.Run(ctx, sessionID, userInput)
```

### 添加测试

```go
package agent

import (
    "context"
    "testing"
    "github.com/cloudwego/eino/schema"
)

func TestMyAgentFeature(t *testing.T) {
    mockLLM := &mockChatModel{
        responses: []*generateResponse{
            {msg: &schema.Message{Role: schema.Assistant, Content: "Hello!"}},
        },
    }
    mem := newMockMemory()
    reg := tool.NewToolRegistry()
    agent := NewReActAgent(mockLLM, mem, reg, 5)

    resp, err := agent.Run(context.Background(), "test-session", "Hi")
    if err != nil {
        t.Fatalf("Run failed: %v", err)
    }
    if resp != "Hello!" {
        t.Errorf("expected 'Hello!', got '%s'", resp)
    }
}
```

---

## 架构决策记录

### ADR-001: 统一 Agent 接口 (2026-06-14)

**决策**: 定义 `agent.Agent` 接口作为三种实现的统一抽象。

**上下文**: 原来 `main.go` 直接依赖 `*agent.ReActAgent`，无法切换到 Graph 或 ADK。

**后果**:
- ✅ `main.go` 可通过 `AGENT_TYPE` 环境变量切换实现
- ✅ 新增 `GraphAgent` 包装器和 `ADKRunnerAdapter` 适配器
- ✅ 测试可通过接口 mock 任意实现
- ⚠️ `ADKRunnerAdapter.Stream()` 通过 goroutine + channel 包装 ADK 事件迭代

### ADR-002: Pregel Graph 为默认引擎 (2026-06-14)

**决策**: 将默认 Agent 实现从手写 ReAct 改为 Pregel Graph。

**上下文**: 评审发现手写 ReAct 的 `Stream()` 有双重 LLM 调用问题，而 Graph 原生支持流式。

**后果**:
- ✅ 流式输出从 Generate+Stream 双调用优化为单次 Stream 调用
- ✅ 状态管理由 `ProcessState` 自动化
- ⚠️ 手写 ReAct 保留为 `AGENT_TYPE=react` 供学习参考

### ADR-003: ADK Memory 集成使用外部 MemoryStore (2026-06-14)

**决策**: 移除 `adkHistoryKey` context 注入，改为通过 `WithMemory().Run()` 链式调用管理记忆。

**上下文**: ADK v0.9.x 的对话历史管理 API 尚未稳定，直接通过 context value 注入是非标准做法。

**后果**:
- ✅ 移除了自创的 `adkHistoryKey{}` context key
- ✅ Memory 管理方式与 ReAct 和 Graph 实现保持一致
- ✅ `ADKRunnerAdapter` 提供统一的 `Agent` 接口适配
- ⚠️ ADK 的官方 Memory/Middleware 机制留待后续升级

### ADR-004: 流式 API 统一为 POST (2026-06-14)

**决策**: SSE 流式端点从 `GET + Query Param` 改为 `POST + JSON Body`。

**上下文**: GET 方式有 URL 长度限制（~8KB），中文需额外编码，且不符合 SSE 最佳实践。

**后果**:
- ✅ 消除了 URL 长度限制
- ✅ 中文/特殊字符无需手动编码
- ✅ 请求格式与非流式端点保持一致
- ⚠️ 客户端调用方式变更（由 curl URL 参数改为 POST JSON）

---

## License

Apache-2.0
