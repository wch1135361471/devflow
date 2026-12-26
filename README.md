# DevFlow

一个轻量的本地研发工作流 CLI。你提出需求、审阅设计并批准，DevFlow 在独立 Git worktree
中执行开发、检查、评审和有限返工，最后向 GitHub 发起 Pull Request（PR）。

**当前状态**　首个可运行原型。Go 标准库实现，前台执行，无 Web 页面、数据库或常驻服务。
选择哪个 coding harness 由任务配置决定。核心流程不依赖某个模型、SDK 或会话 ID。

## 架构

```mermaid
flowchart TD
    CLI["main.go · plan / approve"] --> T["task.json · 需求、设计、配置、基线"]
    CLI --> P["规划命令"]
    P --> T
    T --> A{"人工核对并批准摘要"}
    A --> W["workflow.go · 开发与验证循环"]
    W --> D["开发命令"]
    D --> G["路径检查、Git 暂存树、diff --check"]
    G --> C["项目检查命令"]
    C -->|通过| R["独立评审命令"]
    C -->|失败| W
    R -->|REWORK| W
    R -->|PASS| V["核对快照与目标分支"]
    V --> B["创建远端任务分支"]
    B --> PR["gh pr create"]
```

| 文件 | 职责 | 边界 |
| --- | --- | --- |
| main.go | 解析命令、获取基线、建立 worktree、保存任务和校验审批 | 不解析模型私有协议 |
| harness.go | 校验命令配置、管理子进程、读取结果、解析评审结论 | 不决定是否发布 |
| workflow.go | 控制返工预算、检查路径和快照、提交、推送和创建 PR | 不识别 Harness 品牌 |
| workflow_test.go | 用临时 Git 仓库、不同命令和模拟 gh 验证流程 | 不调用真实模型或远端账号 |

**两个独立选择**　工作执行端是可替换的 CLI，代码托管端当前只实现 GitHub origin 和 gh。
更换 Harness 只改配置。接入 GitLab MR 则需要实现发布逻辑，不能靠切换模型完成。

## 运行

需要 macOS 或 Linux、Go 1.22+、Git、已登录的 GitHub CLI，以及自己选择的非交互执行工具。
仅在可信仓库和可信命令配置下使用。先在测试仓库试跑，确认 Git 身份、推送权限与 gh 登录。

```sh
go build -o /tmp/devflow .
cp example.json /tmp/devflow-task.json
cd /path/to/your/repo
# 编辑配置，替换目标分支、允许修改的现有目录、三个角色和项目检查命令
/tmp/devflow plan /tmp/devflow-task.json "给用户列表增加状态筛选，保持原分页行为"
```

plan 从 origin 获取目标分支，忽略主工作区的本地改动。终端显示设计、允许路径、发布目标、
任务目录及审批命令。任务保存在系统用户配置目录的 devflow/task-*/ 下，源码在其 tree/ 内。

先核对 task.json 中的需求、设计、验收条件、基线、命令和远端。需要修改时重新 plan，
不要手改审批文件。确认后执行输出中的命令，形如

```sh
/tmp/devflow approve "<任务目录>" "<task.json 的 SHA-256>"
```

**批准会触发真实推送和 PR 创建。** 首行需求作为 PR 标题，正文包含候选提交 ID。
保留终端直到命令结束。不会自动合并，也不等待远端 CI 或 Codecheck 通过。

## 为不同任务选择 Harness

[example.json](example.json) 示范 Claude Code 规划、Codex 开发和独立评审。
也可将三者全部替换为团队自己的命令，例如下面的配置。示例中的 team-agent 需要自行提供。

```json
{
  "target": "main",
  "paths": ["internal/users"],
  "plan": ["team-agent", "plan"],
  "develop": ["team-agent", "implement"],
  "review": ["team-agent", "audit"],
  "check": ["make", "test"]
}
```

每次 plan 读取一份配置并将其复制到任务。不同任务可以选不同 Harness，同一任务也能混用。
命令按 argv 直接执行，工作目录为任务 worktree。不要将令牌写到参数、配置或远端 URL 中。

| 角色 | stdin | stdout 和退出状态 |
| --- | --- | --- |
| plan | 需求、调研和设计要求 | 非空 Markdown 设计，退出 0，保持工作区干净 |
| develop | 原始需求、批准设计、路径和最近一次失败信息 | 非空变更摘要，退出 0，只改文件 |
| review | 基线、需求、批准设计及检查输出 | 第一行严格为 PASS 或 REWORK，后续行提供证据 |
| check | 空 | 退出 0 代表通过，输出送入评审 |

每次调用启动独立进程，单次上限 30 分钟。日志请写 stderr。只提供 SDK、流式 JSON 或交互界面
的工具需要一个包装命令转换输入输出。包装器负责会话隔离、只读权限、认证和工具授权。
不要让评审复用开发上下文。DevFlow 不会自动校验第三方执行器的权限设置。

## 一次批准能做什么

1. SHA-256 绑定整个任务文件，排他文件锁阻止同时批准同一任务。摘要用于发现修改，不是身份认证。
2. 只暂存 paths 指定的文件或目录，拒绝范围外的 Git 可见变更。使用精确相对路径，不支持通配符。
3. 最多执行三轮开发。diff 检查失败、测试失败或 REWORK 时将反馈交给下一轮。
   无效评审、执行器异常、空变更或路径越界直接终止。
4. 提交前检查索引和工作树，提交后核对树对象及父提交，发布前重查远端基线。
   推送使用要求远端任务分支不存在的 lease，拒绝覆盖已有分支。
5. gh 创建 PR 后输出结果。失败时保留现场。如果已推送，请先在 GitHub 按任务分支核对 PR，
   避免重复创建。当前没有自动恢复、自动清理或远端结果对账。

## 使用边界

- Worktree 共享 Git 元数据。子进程继承本机环境，项目脚本和执行器可以访问本机资源。
  路径校验不构成系统沙箱。不要运行不可信配置或未经审查的第三方代码。
- 检查输出会交给选定的评审工具，控制台可能显示错误输出。使用前确认敏感信息和模型数据策略。
- 设计与评审是文本协议，程序只能检查格式、退出码与 Git 快照，无法证明验收证据充分。
  忽略文件、外部依赖和远端 CI 仍需独立验证。任务目录和分支保留供排查，确认无用后再清理。

## 验证

```sh
go test -race ./...
go vet ./...
git diff --check
```

本地测试覆盖摘要失效、越界文件、评审格式、返工、重复批准和推送到临时裸仓库。
真实模型组合及 GitHub PR 创建需在已授权的测试项目另行联调。
