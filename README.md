# agentssv1 — Go AI Agent

基于 [Eino](https://github.com/cloudwego/eino) v0.9.6 构建的 ReAct 模式 AI Agent 系统。

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://golang.org)
[![Eino](https://img.shields.io/badge/Eino-v0.9.6-blue)](https://github.com/cloudwego/eino)
[![Tests](https://img.shields.io/badge/tests-66%20passing-brightgreen)](#)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](#license)

---

## 系统架构总览

```mermaid
graph TB
    subgraph HTTP["HTTP Layer (cmd/agent/)"]
        GIN["Gin HTTP Server<br/>REST + SSE"]
        ENV["AGENT_TYPE env<br/>react / graph / adk"]
    end

    subgraph AGENT["Agent Layer (internal/agent/)"]
        IFACE["Agent Interface<br/>Run(ctx, sessionID, input)"]
        REACT["ReActAgent<br/>(手写循环)"]
        GRAPH["GraphAgent ★<br/>(Pregel Graph)"]
        ADK["ADKRunnerAdapter<br/>(ADK Runner)"]
    end

    subgraph WORKFLOW["Workflow Layer (internal/workflow/)"]
        WF_REG["Registry<br/>WorkflowHandler"]
        WF_CP["compose.Workflow<br/>report / rag"]
        WF_ADK["ADK Collaboration<br/>writing / research / refine"]
    end

    subgraph INFRA["Infrastructure Layer (internal/)"]
        LLM["llm/<br/>ChatModel Factory"]
        TOOL["tool/<br/>Tool Registry"]
        MEM["memory/<br/>InMemoryStore"]
        CB["callbacks/<br/>LogHandler"]
        CKPT["checkpoint/<br/>CheckPointStore"]
    end

    GIN --> IFACE
    ENV --> GIN
    IFACE --> REACT
    IFACE --> GRAPH
    IFACE --> ADK
    GIN --> WF_REG
    WF_REG --> WF_CP
    WF_REG --> WF_ADK
    REACT & GRAPH & ADK --> LLM & TOOL & MEM & CB
    WF_CP & WF_ADK --> LLM & TOOL & MEM & CB & CKPT
```

---

## 特性

- **两种编排范式** — 单 Agent (Pregel Graph / ReAct / ADK) + 多步骤 Workflow (compose + ADK 协作)
- **三种 Agent 实现可切换** — Pregel Graph（默认）、手写 ReAct 循环（legacy）、ADK ChatModelAgent
- **五种 Workflow 场景** — 报告生成、RAG 问答、协作写作、并行研究、循环精炼
- **原生 SSE 流式** — 基于 `compiledGraph.Stream`，非模拟分块
- **Tool 系统** — Eino 标准 `InvokableTool` 接口，注册/发现/执行全流程
- **会话记忆** — 线程安全的内存 `InMemoryStore`，深拷贝隔离，跨轮对话持久化
- **Callback 可观测** — `OnStart` / `OnEnd` / `OnError` 三阶段日志，含 `sessionID` 关联
- **Checkpoint 持久化** — 内存版 `CheckPointStore`，支持 ADK 中断/恢复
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

### Agent API 调用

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

### Workflow API 调用

```bash
# 列出可用工作流
curl http://localhost:8080/api/v1/workflow

# 调用 RAG 问答工作流
curl -X POST http://localhost:8080/api/v1/workflow/rag \
  -H "Content-Type: application/json" \
  -d '{"question":"What is Go goroutine?"}'
```

---

## Agent 实现

### Pregel Graph 数据流（默认路径）

```mermaid
graph TB
    START(["用户输入"]) --> INIT["Init Node<br/>加载历史 + 初始化 State"]
    INIT --> LLM["ChatModel<br/>Generate / Stream"]
    LLM --> BRANCH{"ToolCall?"}
    BRANCH -->|"是"| TOOLS["ToolsNode<br/>执行工具"]
    BRANCH -->|"否"| OUTPUT["Output Node<br/>返回结果"]
    TOOLS --> LLM
```

关键特性：
- **原生流式**: `compiledGraph.Stream()` 直接返回 `*schema.StreamReader[*schema.Message]`
- **状态管理**: `compose.WithGenLocalState` 管理 `AgentState`（消息 + 迭代计数）
- **条件路由**: `compose.NewGraphBranch` 实现 ToolCall 判断
- **内存持久化**: StatePre/PostHandler 中调用 `MemoryStore.AppendMessage`

### Agent 选型决策

```mermaid
graph LR
    Q{"选择 Agent 实现"} --> PROD["生产环境"]
    Q --> LEARN["学习原理"]
    Q --> HITL["需要中断/恢复"]
    PROD --> GRAPH["Pregel Graph ★<br/>AGENT_TYPE=graph"]
    LEARN --> REACT["手写 ReAct<br/>AGENT_TYPE=react"]
    HITL --> ADK["ADK Runner<br/>AGENT_TYPE=adk"]
```

### 三种实现对比

| 维度 | Pregel Graph 🏆（默认） | 手写 ReAct（legacy） | ADK |
|------|------------------------|---------------------|-----|
| **AGENT_TYPE** | `graph` | `react` | `adk` |
| **编排引擎** | Eino Pregel DAG | 手写 `for` 循环 | ADK Runner |
| **流式** | 原生 `Stream()` | 修复为单次 `Stream()` | ADK `Query` 迭代器 |
| **状态管理** | `ProcessState` | 手动 `append` | ADK 内置 |
| **Tool 调用** | `ToolsNode` | 手动 `InvokableRun` | ADK 内置 |
| **中断/恢复** | ❌ 未启用 | ❌ | ✅ 内置 |
| **代码量** | ~170 行 | ~230 行 | ~100 行 + 适配器 |
| **适用场景** | **生产推荐** | 教学/学习 | 探索 ADK 能力 |

---

## Workflow 编排

支持两种 Eino 编排路线，覆盖 5 种确定性工作流场景。

### 路线对比

| 路线 | API | 适用场景 | 核心优势 |
|------|-----|---------|---------|
| **compose.Workflow** | `compose.NewWorkflow` | 数据流水线、RAG、固定流程 | 字段级映射、控制/数据流分离、类型安全 |
| **ADK Agent 协作** | `SequentialAgent / ParallelAgent / LoopAgent` | 多 Agent 分工协作 | 内置 ReAct 循环、SessionValues、Checkpoint |

### 场景 1: 报告生成 (compose.Workflow)

```mermaid
graph LR
    INPUT["ReportInput<br/>{topic}"] --> SEARCH["Search Node<br/>WebSearchTool"]
    SEARCH -->|"MapFields(Results)"| ANALYSIS["Analysis Node<br/>ChatModel 分析"]
    ANALYSIS -->|"MapFields(Summary)"| REPORT["Report Node<br/>ChatModel 生成"]
    REPORT --> OUTPUT["ReportOutput<br/>{report}"]
```

### 场景 2: RAG 问答 (compose.Workflow)

```mermaid
graph LR
    Q["RAGInput<br/>{question}"] --> RW["Rewrite Node<br/>LLM 重写查询"]
    Q -.->|"MapFields(Question)"| ANS
    RW --> RET["Retrieve Node<br/>文档检索"]
    RET -->|"MapFields(Documents)"| ANS["Answer Node<br/>LLM 生成答案"]
    ANS --> OUT["RAGOutput<br/>{answer, sources}"]
```

### 场景 3: 协作写作 (ADK SequentialAgent)

```mermaid
graph LR
    TOPIC["WritingInput<br/>{topic}"] --> R["Researcher Agent<br/>搜索信息"]
    R --> W["Writer Agent<br/>撰写文章"]
    W --> E["Editor Agent<br/>润色校对"]
    E --> ART["WritingOutput<br/>{article}"]
```

### 场景 4: 并行研究 (ADK ParallelAgent + SequentialAgent)

```mermaid
graph TB
    Q1["ResearchInput<br/>{question}"] --> PARA["ParallelAgent"]
    PARA --> NEWS["News Agent<br/>新闻搜索"]
    PARA --> KNOW["Knowledge Agent<br/>百科搜索"]
    NEWS & KNOW --> SUM["Summary Agent<br/>综合汇总"]
    SUM --> OUT1["ResearchOutput<br/>{answer}"]
```

### 场景 5: 循环精炼 (ADK LoopAgent)

```mermaid
graph TB
    C["RefineInput<br/>{content}"] --> LOOP{"Loop<br/>MaxRounds"}
    LOOP --> W1["Writer Agent<br/>修改内容"]
    W1 --> R1["Reviewer Agent<br/>评审质量"]
    R1 -->|"未通过"| LOOP
    R1 -->|"通过 [ACCEPT]"| DONE["RefineOutput<br/>{content, rounds}"]
```

### 添加自定义 Workflow

```go
// 1. 定义输入输出类型
type MyInput struct { Topic string `json:"topic"` }
type MyOutput struct { Result string `json:"result"` }

// 2. 实现工厂函数 → WorkflowHandler
func NewMyWorkflow(ctx context.Context, cm model.ToolCallingChatModel) (workflow.WorkflowHandler, error) {
    wf := compose.NewWorkflow[*MyInput, *MyOutput]()
    // ... 添加节点和边 ...
    compiled, _ := wf.Compile(ctx)
    return func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
        var req MyInput
        json.Unmarshal(raw, &req)
        out, _ := compiled.Invoke(ctx, &req)
        return json.Marshal(out)
    }, nil
}

// 3. 在 cmd/agent/main.go 中注册
wfRegistry.Register("myworkflow", myHandler)
```

---

## API 参考

### 端点一览

| 方法 | 路径 | 说明 | 超时 |
|------|------|------|------|
| `GET` | `/health` | 健康检查 | — |
| `POST` | `/api/v1/chat` | Agent 聊天 | 30s |
| `POST` | `/api/v1/chat/stream` | Agent 流式聊天 (SSE) | 60s |
| `GET` | `/api/v1/workflow` | 列出可用工作流 | — |
| `POST` | `/api/v1/workflow/:type` | 调用指定工作流 | 120s |

### 请求/响应格式

**Agent 聊天**:
```json
// POST /api/v1/chat
{"message": "用户消息", "session_id": "可选-会话标识"}
→ {"message": "助手回复"}
```

**Workflow 调用**:
```json
// POST /api/v1/workflow/report
{"topic": "Go concurrency", "session_id": "可选"}
→ {"report": "报告内容..."}
```

**SSE 事件**:
| 事件 | 数据 | 说明 |
|------|------|------|
| `message` | 文本片段 | 逐 token 输出 |
| `error` | `{"error":"..."}` | 错误 |
| `done` | `[DONE]` | 流结束 |

---

## 项目结构

```mermaid
graph TB
    subgraph CMD["cmd/"]
        AGENT["agent/main.go<br/>HTTP Server + SSE"]
        EXAMPLE["example/main.go<br/>CLI Demo"]
        WFCLI["workflow/main.go<br/>Workflow CLI"]
    end

    subgraph INT["internal/"]
        subgraph AGT["agent/"]
            A1["agent.go<br/>Agent Interface"]
            A2["graph.go + graph_agent.go<br/>Pregel Graph ★"]
            A3["react_agent.go<br/>手写 ReAct"]
            A4["adk_agent.go<br/>ADK Wrapper"]
        end

        subgraph WF["workflow/"]
            W1["workflow.go + types.go<br/>Registry"]
            W2["report_workflow.go<br/>compose.Workflow"]
            W3["rag_workflow.go<br/>compose.Workflow"]
            W4["writing_workflow.go<br/>ADK Sequential"]
            W5["research_workflow.go<br/>ADK Parallel"]
            W6["refine_workflow.go<br/>ADK Loop"]
            W7["checkpoint.go<br/>CheckPointStore"]
        end

        subgraph SUPPORT["support/"]
            LLM["llm/eino_client.go"]
            TOOL["tool/registry.go"]
            MEM["memory/store.go"]
            CB["callbacks/handler.go"]
        end
    end

    AGENT --> AGT
    AGENT --> WF
    WFCLI --> WF
    AGT --> SUPPORT
    WF --> SUPPORT
```

---

## 工程化

### CI 流水线 (GitHub Actions)

```mermaid
graph LR
    PUSH["git push<br/>main / PR"] --> LINT["golangci-lint"]
    PUSH --> VET["go vet"]
    PUSH --> TEST["go test -race"]
    PUSH --> BUILD["go build"]
    TEST --> COV["Upload Coverage<br/>codecov"]
```

### Docker 多阶段构建

```mermaid
graph LR
    SRC["Source Code"] --> STAGE1["Stage 1: builder<br/>golang:1.21-alpine<br/>go build -ldflags='-s -w'"]
    STAGE1 --> STAGE2["Stage 2: runtime<br/>alpine:3.19<br/>~15MB 最终镜像"]
    STAGE2 --> RUN["docker run<br/>ENTRYPOINT /agent"]
```

### 常用命令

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
task build:server    # 构建 HTTP 服务器
task build:example   # 构建 CLI 示例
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
    var params struct { Query string `json:"query"` }
    if err := json.Unmarshal([]byte(argsJSON), &params); err != nil {
        return "", fmt.Errorf("invalid args: %w", err)
    }
    return fmt.Sprintf("Search results for '%s': ...", params.Query), nil
}
```

注册工具只需在 `main.go` 中添加一行：

```go
toolRegistry.Register(&MySearchTool{})
```

> ⚠️ 当前内置的 `WebSearchTool` 和 `DatabaseQueryTool` 均为 **DEMO ONLY** 存根。生产部署前请替换 `InvokableRun` 实现为真实 API 调用。

### 切换 Agent 实现

通过 `AGENT_TYPE` 环境变量切换：

```bash
AGENT_TYPE=graph go run ./cmd/agent/   # Pregel Graph（默认，推荐生产）
AGENT_TYPE=react go run ./cmd/agent/   # 手写 ReAct 循环（legacy）
AGENT_TYPE=adk   go run ./cmd/agent/   # ADK ChatModelAgent（支持中断/恢复）
```

切换时无需修改代码 — 所有实现均通过统一的 `Agent` 接口暴露。

### 添加测试

```go
// 使用 mockChatModel 和 mockMemory 进行单元测试
func TestMyAgent(t *testing.T) {
    cm := &mockChatModel{
        responses: []*generateResponse{
            {msg: &schema.Message{Role: schema.Assistant, Content: "Hello!"}},
        },
    }
    mem := newMockMemory()
    agent := NewReActAgent(cm, mem, reg, 5)

    resp, err := agent.Run(context.Background(), "test-session", "Hi")
    // ... 断言 ...
}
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
| **Workflow (compose)** | ✅ **已使用** | `compose.NewWorkflow` 字段级映射 DAG |
| **ADK SequentialAgent** | ✅ **已使用** | 多 Agent 顺序协作（写作场景） |
| **ADK ParallelAgent** | ✅ **已使用** | 多 Agent 并发执行（研究场景） |
| **ADK LoopAgent** | ✅ **已使用** | Agent 循环精炼（优化场景） |
| **CheckPointStore** | ✅ **已实现** | 内存版 CheckPointStore 支持中断/恢复 |
| `Chain` | ❌ 未使用 | Graph 可完全替代 |
| `ChatTemplate` | ❌ 未使用 | 可参考后续路线添加 |
| `Retriever` / RAG | ❌ 未使用 | 当前 RAG 使用简化版函数回调 |
| `Interrupt` / `Resume` | ❌ 未启用 | CheckPointStore 已实现，等待 ADK 集成 |
| Multi-Agent Hosting | ❌ 未使用 | 后续路线 |
| ADK Middleware | ❌ 未使用 | ADK 模式可用 |
| Eino Dev 插件 | ❌ 未使用 | 可视化编排 |

---

## 架构决策记录

### ADR-001: 统一 Agent 接口

```mermaid
graph LR
    PROBLEM["问题: main.go 直接耦合具体 Agent 类型"] --> DECISION["决策: 定义 Agent 接口<br/>(Run + Stream)"]
    DECISION --> RESULT["结果: AGENT_TYPE 无代码切换<br/>3 个实现共享同一接口"]
```

### ADR-002: Pregel Graph 为默认引擎

```mermaid
graph LR
    COMPARE["对比选项"] --> GRAPH["Pregel Graph<br/>✅ 原生流式<br/>✅ 精确编排<br/>✅ State 管理"]
    COMPARE --> REACT["手写 ReAct<br/>❌ 双重 LLM 调用<br/>❌ 手动状态管理"]
    COMPARE --> ADK["ADK<br/>✅ 中断/恢复<br/>⚠️ 黑盒抽象"]
    GRAPH --> WIN["选择: Pregel Graph ★"]
```

### ADR-003: ADK Memory 集成

```mermaid
graph LR
    OLD["旧方案: adkHistoryKey context 注入"] --> FAIL["问题: ADK 内部管理自身状态"]
    FAIL --> NEW["新方案: 外部 MemoryStore<br/>Run 前 Load / Run 后 Save"]
    NEW --> OK["结果: 清晰的责任边界"]
```

### ADR-004: 流式 API 统一为 POST

```mermaid
graph LR
    GET["GET /api/v1/chat/stream<br/>query params"] --> ISSUE["问题: 特殊字符编码、长度限制"]
    ISSUE --> POST["POST /api/v1/chat/stream<br/>JSON body"]
    POST --> BENEFIT["优势: session_id 统一、JSON 验证"]
```

---

## License

Apache-2.0
