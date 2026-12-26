# DevFlow

一个轻量的本地研发工作流 CLI。你提出需求、审阅设计并批准，DevFlow 在独立 Git worktree
中执行开发、检查、评审和有限返工，默认只创建本地提交，按需启用 GitHub PR。

**当前状态**　Go 标准库实现，按需启动后台进程，无 Web 页面、数据库或常驻服务。
选择哪个 coding harness 由任务配置决定。核心流程不依赖某个模型、SDK 或会话 ID。

## 架构

```mermaid
flowchart TD
    S["Codex / Claude Code / Antigravity"] --> CLI["通用 Skill → devflow CLI"]
    CLI --> J["jobs.go · 按任务加锁、后台执行、保存状态"]
    J --> T["task.json · 需求、设计、配置、基线"]
    J --> P["规划命令"]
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
    V --> L["默认交付本地分支与提交"]
    L -->|可选| B["创建远端任务分支"]
    B --> PR["gh pr create"]
```

| 文件 | 职责 | 边界 |
| --- | --- | --- |
| skills/devflow | 对话入口，展示设计和审批结果 | 不执行模型输出里的命令 |
| project.go | 识别项目、保存用户配置 | 不加载仓库中的任意配置 |
| jobs.go | 任务状态、文件锁、独立进程、版本审批 | 无常驻服务 |
| main.go | 解析命令、获取基线、建立 worktree、保存任务和校验审批 | 不解析模型私有协议 |
| harness.go | 校验命令配置、管理子进程、读取结果、解析评审结论 | 不决定是否发布 |
| workflow.go | 控制返工预算、检查路径和快照、提交、推送和创建 PR | 不识别 Harness 品牌 |
| workflow_test.go | 用临时 Git 仓库、不同命令和模拟 gh 验证流程 | 不调用真实模型或远端账号 |

**两个独立选择**　工作执行端是可替换的 CLI，代码托管端当前只实现 GitHub origin 和 gh。
更换 Harness 只改配置。接入 GitLab MR 则需要实现发布逻辑，不能靠切换模型完成。

## 安装与对话

macOS 或 Linux 上从源码安装需要 Go 1.22+、Git。运行需要已登录的非交互式编程工具、
项目测试工具、Git 提交身份和至少一个本地提交。本地模式无需 GitHub CLI 或远端。

```sh
./install.sh
```

安装到 ~/.local/bin。脚本同时将 [通用 Skill](skills/devflow/SKILL.md) 安装到
~/.agents/skills、~/.claude/skills 和 ~/.gemini/config/skills。打开业务仓库，新建对话。

- Codex 输入「$devflow 给用户列表增加状态筛选，先让我审设计」。
- Claude Code 输入「/devflow 给用户列表增加状态筛选，先让我审设计」。
- Antigravity 输入「使用 devflow 技能处理用户列表筛选需求，先给我设计」。
- 查看设计后回复「补充跨租户测试，重新设计」或「批准刚才展示的版本，后台开发」。
- 切换客户端时在同一仓库说「用 devflow 列出任务，展示任务 ID 对应的设计」。核对后再审批。

对话入口与执行器独立。默认优先使用 PATH 中的 Codex，否则尝试 Claude Code。
Antigravity 可作为入口，执行仍需本机可用的 CLI。宿主可能要求许可才能写入用户配置目录、
创建 worktree 或启动后台进程。若宿主回收子进程，可在普通终端恢复。没有自动消息推送。

## 命令行

```sh
cd /path/to/your/repo
devflow start "给用户列表增加状态筛选，保持原分页行为"
devflow list
devflow status 12ab34cd
devflow review 12ab34cd
devflow reject 12ab34cd "请补充权限边界"   # 可选
devflow review 12ab34cd                 # 等新设计完成
devflow approve 12ab34cd v2-123456789abc
devflow logs 12ab34cd
devflow resume 12ab34cd                 # 仅用于已中断任务
```

ID 与版本为示例。review 打印真实审批命令，Skill 负责传递版本。
start 自动生成配置，识别常见源码目录、Go、pytest 和 npm 测试。检测失败时按提示修改
project.json。devflow init 可查看路径，devflow init FILE 可导入已核对的 JSON 配置。
配置只影响新任务。默认从本地 HEAD 建立独立分支，不含未提交改动，不自动合并。
完成后 status 输出提交、分支和 worktree。使用 git show 查看本地提交。

任务在用户配置目录的 devflow/<仓库标识>/<ID>/，按 Git common dir 分组。
state.json 保存阶段、版本和任务快照，task.json 保存审批内容，log 记录执行，
tree 是开发目录。跨客户端需同一账号、同一个本地仓库及一致的用户配置目录。
后台进程独立于终端，审批等待时退出。机器重启后需手动 resume。
恢复开发会检查 HEAD 和范围并重跑开发验证，每次恢复重新计轮，无法续接模型内部会话。
遇到 HEAD 意外变化会停止并保留现场，禁止自动清理。

**可选发布**　在配置中显式设置 "publish" 为 true 并指定 target，需配置 origin、
Git 推送权限及 gh 登录。从远端目标分支取基线，批准后推送任务分支并创建 PR。
本地模式不发起 Git 远端操作，模型和项目命令可能联网。旧的前台 plan CONFIG REQUEST
仍可使用，旧任务按原始远端信息交付。不要把令牌放进 Git URL。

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

每次 start 读取一份配置并将其复制到任务。不同任务可以选不同 Harness，同一任务也能混用。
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
   避免重复创建。resume 核对已推送的 SHA 与同分支 PR。申请结果不明时停止，不重复创建。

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

本地测试覆盖后台进程、纯本地交付、发布中断对账、摘要失效、越界文件、评审格式、返工、重复批准和推送到临时裸仓库。
真实模型组合及 GitHub PR 创建需在已授权的测试项目另行联调。
