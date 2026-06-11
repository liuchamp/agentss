# agentssv1 架构优化计划

> 基于 [ARCHITECTURE_REVIEW.md](../ARCHITECTURE_REVIEW.md) 制定的详细执行计划

## 阶段总览

| 阶段 | 时间 | 重点 |
|------|------|------|
| **P0** | Day 1-3 | 阻塞项修复 (go.mod、统一 LLM) |
| **P1** | Day 4-10 | 核心重构 (类型替换、Graph、可观测、内存) |
| **P2** | Day 11-15 | 功能增强 (流式、ADK) |
| **P3** | Day 16-18 | 文档与质量 (测试、README) |

---

## P0: 阻塞项修复

### P0.1 修复 go.mod

```bash
# 替换为真实版本
go get github.com/cloudwego/eino@v0.9.6
go get github.com/cloudwego/eino-ext@v0.9.6
go mod tidy
```

- 验证: `go build ./...` 成功

### P0.2 统一 LLM 客户端

**目标**: 移除 `internal/llm/client.go`，全面使用 Eino `ChatModel`

**步骤**:
1. 创建 `internal/llm/eino_client.go` 适配器
2. 更新 `react_agent.go` 接口定义，改用 `model.ChatModel`
3. 修改 `example.go` 使用新客户端
4. 删除 `internal/llm/client.go`

**涉及文件**:
| 文件 | 操作 |
|------|------|
| `internal/llm/eino_client.go` | 新建 |
| `internal/agent/react_agent.go` | 修改 (LLMClient 接口 + ReActAgent) |
| `cmd/agent/example.go` | 修改 |
| `cmd/agent/main.go` | 修改 |
| `internal/llm/client.go` | 删除 |

---

## P1: 核心重构

### P1.1 替换自定义类型

| 当前类型 | 替换为 |
|----------|--------|
| `agent.ToolCall` | `schema.Message.ToolCalls` |
| `tool.ToolDef` | `schema.ToolInfo` |
| `tool.Tool` 接口 | `eino-ext/tools` 标准接口 |
| `agent.LLMResponse` | `*schema.Message` |

### P1.2 重构为 Eino Pregel Graph

```
internal/agent/
├── graph.go          # Graph 编译与运行
├── nodes/
│   ├── llm_node.go   # ChatModel Node
│   ├── tool_node.go  # ToolsNode (eino-ext)
│   └── condition.go  # 条件边逻辑
└── state.go          # 图级 State 定义
```

### P1.3 接入 Callbacks 可观测性

```go
// internal/callbacks/log_handler.go
type LogHandler struct{}
```

### P1.4 简化 MemoryStore

- 移除 `MessageEntry` 结构
- 直接存储 `[]*schema.Message`

---

## P2: 功能增强

### P2.1 流式响应支持

新增 SSE 端点 `/api/v1/chat/stream`

### P2.2 ADK ChatModelAgent 替代方案

```go
agent := adk.NewChatModelAgent(ctx, &adk.AgentConfig{
    Model: chatModel,
    Tools: tools,
})
```

---

## P3: 文档与质量

### P3.1 对齐 README

删除未实现功能声明；仅保留已实现的能力。

### P3.2 单元测试

| 文件 | 测试重点 |
|------|----------|
| `internal/memory/store_test.go` | 并发读写、序列化 |
| `internal/tool/registry_test.go` | 注册/查找、参数校验 |
| `internal/agent/graph_test.go` | Graph 编译、循环、ToolCall |
| `cmd/agent/main_test.go` | HTTP 端点、SSE |

---

## 交付物清单

| 类别 | 文件 | 操作 |
|------|------|------|
| 核心重构 | `internal/agent/graph.go` | 新建 |
| | `internal/agent/nodes/*.go` | 新建 |
| | `internal/agent/state.go` | 新建 |
| | `internal/llm/eino_client.go` | 新建 |
| | `internal/callbacks/log_handler.go` | 新建 |
| 清理 | `internal/llm/client.go` | 删除 |
| | `internal/agent/react_agent.go` | 大幅修改 |
| | `internal/tool/registry.go` | 大幅修改 |
| 配置 | `go.mod` | 修改 |
| 测试 | `*_test.go` (4 个文件) | 新建 |
| 文档 | `README.md` | 重写 |
| | `ARCHITECTURE.md` | 新建 |

---

## 验收标准

1. **功能**: `example.go` 与 `main.go` 都能完整跑通 ReAct 循环
2. **架构**: 无自定义 LLM/Tool 类型；核心编排由 Eino Graph 驱动
3. **流式**: `/api/v1/chat/stream` 返回 SSE 分块
4. **可观测**: `OnStart/OnEnd/OnError` 日志输出
5. **测试**: `go test ./...` 通过
6. **文档**: README 与代码库 100% 对齐
