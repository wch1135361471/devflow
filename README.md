# DevFlow

一个轻量的本地研发工作流 CLI。你提出需求、审阅设计并批准，DevFlow 在独立 Git worktree
中执行开发、检查、评审和有限返工，默认只创建本地提交，按需启用 GitHub PR。

**当前状态**　Go 后台进程按任务启动。可选的本地 Web 工作台内嵌在同一个可执行文件中，无需数据库。
选择哪个 coding harness 由任务配置决定。核心流程不依赖某个模型、SDK 或会话 ID。

## 架构

```mermaid
flowchart TD
    UI["浏览器 · React Flow"] --> API["本机 HTTP API + SSE"]
    API --> CLI
    S["Codex / Claude Code / Antigravity"] --> CLI["通用 Skill → devflow CLI"]
    CLI --> F["YAML / JSON → 校验节点和 Skill"]
    F --> J["jobs.go · 按任务加锁、后台执行、保存状态"]
    J --> T["task.json · 需求、设计、配置、基线"]
    J --> P["规划命令"]
    P -->|存在关键歧义| Q["待澄清"]
    Q -->|回答后重新规划| P
    P --> T
    T --> A{"人工核对并批准摘要"}
    A --> W["workflow.go · 开发与验证循环"]
    W --> D["串行开发与子任务断点"]
    D --> G["路径检查、Git 暂存树、diff --check"]
    G --> C["项目检查命令"]
    C -->|通过| R["独立评审命令"]
    C -->|失败| W
    R -->|需返工或有未验证项| W
    R -->|评审和逐项验收通过| V["核对快照与目标分支"]
    V --> L["默认交付本地分支与提交"]
    L -->|可选| B["创建远端任务分支"]
    B --> PR["gh pr create"]
    PR --> M["跟进 CI、评论和评审讨论"]
    M -->|有可修复问题| X["限定范围修复、检查、复审、追加提交"]
    X --> M
    M -->|合并条件满足| Y["等待人工合并"]
    Y --> K["本机项目经验"]
    L --> K
```

| 文件 | 职责 | 边界 |
| --- | --- | --- |
| web/src | 工作台、节点编辑器、审批和进度 | React + TypeScript，按需加载画布 |
| ui.go / ui_data.go | 会话校验、项目索引、工作流存储和事件流 | 通过 CLI 启动独立 Worker |
| skills/devflow | 对话入口，展示设计和审批结果 | 不执行模型输出里的命令 |
| delivery.go | 解析澄清问题、拆分开发节点、核对逐条验收结果 | 进度与已批准的设计分开保存 |
| auto.go | 识别需求、选择执行器和 Skills、校验修改清单 | 复用既有节点与审批机制，自动模式只在本地交付 |
| project.go | 识别项目、保存用户配置 | 不加载仓库中的任意配置 |
| stages.go | 解析 YAML、验证顺序、传递节点输出和运行验收命令 | 保留人工审批和提交门禁 |
| skill.go | 解析已有 Skill、记录并校验内容摘要 | 不下载、不复制插件 |
| jobs.go | 任务状态、文件锁、独立进程、版本审批 | 无常驻服务 |
| main.go | 解析命令、获取基线、建立 worktree、保存任务和校验审批 | 不解析模型私有协议 |
| harness.go | 校验命令配置、管理子进程、读取结果、解析评审结论 | 不决定是否发布 |
| follow.go | 查询 GitHub、筛选讨论、诊断和重新验证修复 | 仅跟进批准的 PR，不合并、不替人批准 |
| memory.go | 从近期交付读取项目经验 | 限同一 Git 仓库，规划时作为参考 |
| workflow.go | 控制返工预算、检查路径和快照、提交、推送和创建 PR | 不识别 Harness 品牌 |
| workflow_test.go | 用临时 Git 仓库、不同命令和模拟 gh 验证流程 | 不调用真实模型或远端账号 |

**两个独立选择**　工作执行端是可替换的 CLI，代码托管端当前只实现 GitHub origin 和 gh。
更换 Harness 只改配置。接入 GitLab MR 则需要实现发布逻辑，不能靠切换模型完成。

## 安装与对话

macOS 或 Linux 上从源码安装需要 Go 1.22+、Git、Node.js 22+ 和 npm。运行需要已登录的非交互式编程工具、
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

对话入口与执行器独立。自动模式优先检测已登录的 Codex，随后尝试 Claude Code。
Antigravity 可作为入口，执行仍需本机可用的 CLI。宿主可能要求许可才能写入用户配置目录、
创建 worktree 或启动后台进程。若宿主回收子进程，可在普通终端恢复。没有自动消息推送。

## 本地工作台

在项目目录中运行 `devflow ui`，浏览器将自动打开。首次启动会加入当前 Git 仓库。
如果系统无法自动打开浏览器，用 `devflow ui --no-open` 打印的完整链接访问。
默认仅监听 127.0.0.1:7391，端口占用可用 `devflow ui --port 7392`。

**日常使用只需描述需求、审批设计。** 在工作台输入「修复导出空文件时的崩溃」，点击「开始任务」。
查看设计、允许修改的文件和测试命令，批准或写下反馈退回。批准后后台执行开发、测试、评审与有限返工。
只读评审和调研直接生成报告，无需审批。工作台优先展示待审批任务。

### 自动选择如何工作

1. Web 预览和 CLI 共用本地中英文关键词规则，无需额外模型调用。依次匹配评审、调研、修复、重构，
   其余按功能开发处理。混合需求可能误判，可在提交前用下拉框指定类型。
2. 自动选择已安装、有登录状态或对应环境凭据的执行器，同一任务沿用该工具，各角色独立调用。
   规划优先匹配 `codebase-design`，修复使用 `diagnosing-bugs`，开发、评审和调研分别匹配
   `tdd`、`code-review`、`research`。先查本机同名 Skill，再查 mattpocock-skills 插件。
   缺失时用内置指令，不下载插件。选定的 Skill 内容会随提示发送给执行器。
3. 开发类任务从 HEAD 检测 Go、pytest、Node test 脚本、Cargo、Maven、Gradle 或 Make test。
   未识别验收命令时停止，请在高级工作流中指定。设计必须给出修改清单，自动模式不支持隐藏路径。
   只读任务使用独立的 HEAD 快照，不含未提交改动，也不创建开发分支。
4. 已有 `project.json` 的项目沿用原配置。选择「自动匹配 · 仅本地」可临时覆盖。
   CLI 也可用 `devflow start --mode auto '修复导出崩溃'`，或指定 feature、bugfix、refactor、review、research。
   使用 `devflow review ID` 阅读已完成的只读报告。

### 从需求到验收

自动开发流程复用规划调用，无需填写表单。工作台预览是初判，规划器阅读代码后可在开发、修复、重构之间
调整类型。手选类型保持不变。只读流程和自定义 YAML 仍按原有逻辑执行。

- 规划优先复用本机 grilling。遇到关键业务歧义，任务停在「待澄清」。直接回答即可继续设计。
  CLI 使用 `devflow answer ID '空文件提示用户重新上传'`。回答不会批准设计。
- 审批前核对文件、子任务与验收条件。每个条件必须分配给任务。小需求只建一个任务，复杂需求最多拆成
  12 个串行节点。除 TDD 外，每步可匹配已安装的 frontend-design、diagnosing-bugs、
  codebase-design 或 domain-modeling。规划器不能添加可执行命令、切换发布策略或跳过审批。
- 每步启动独立上下文，共用任务工作区。完成后保存暂存区快照和进度。中断后检查现场再点「恢复任务」
  或运行 `devflow resume ID`。保留未完成步骤的工作区改动并重试该步骤，快照不符时停止。
- 项目检查通过后，独立评审逐条给出通过、失败或无法验证及证据。评审是模型判断，不能替代实际测试。
  缺项或格式错误会中断。未通过或无法验证会自动返工，再次运行检查和评审。含首次开发最多三轮，
  达到上限后保留现场，调整需求后重新发起。任务详情和 `devflow status ID` 可查看最新结果。

### 高级工作流设置

1. 在「项目管理」添加可信本地 Git 仓库的绝对路径。移出列表不会删除项目、任务或提交。
2. 在「工作流」新建模板，或通过上传按钮导入 YAML。点击节点选择 Harness、Skills、
   额外指令和验收命令。上下箭头调整顺序，人工审批位置由执行引擎确定。
   「流程与执行器」设置名称、命令、允许路径及发布选项。更名后保存会创建副本。
3. 校验并保存，点击「使用」或在工作台选择已保存的流程。未选择时沿用该仓库 CLI 默认配置。
   编辑器保存到用户配置目录 devflow/<仓库标识>/flows/，不自动写回业务仓库。
   画布与 YAML 切换会重排格式，保留注释请直接在 YAML 视图编辑和导出。
4. 提交需求，在「任务中心」查看各仓库任务。详情展示节点、轮次、耗时、Markdown 设计、
   最近 128 KiB 日志、任务配置和 Git 差异。差异不包含尚未暂存的新文件。
   点击「退回修改」会重新规划。批准绑定当前版本，审批后运行所选流程，默认只提交本地分支。
5. 中断时检查日志，确认现场后按「恢复任务」。关闭页面或停止 UI 不影响已启动的独立 Worker。
   Ctrl+C 停止当前终端的 UI。旧会话链接在服务重启后失效。

服务按约 1.5 秒间隔检查任务文件，仅在变化时通过 SSE 发送状态。节点时间来自新版 Worker，
不推算模型内部进度。日志是阶段输出，不包含模型实时思维、逐 token 文本或精确费用。
暂不支持运行中强制暂停、终止或任意 DAG 连线。

**仅供可信本机用户使用。** 私有链接的片段携带随机会话令牌，页面加载后移入当前标签页。
不要转发完整链接、代理到公网或共享含凭据的日志。API 检查 Host、Origin 和会话令牌。
工作流可运行本地命令，尤其注意规划命令在审批前即可执行。资源页检测 PATH，不验证模型登录状态。

### 构建与验证

安装脚本执行 npm ci 和 Vite 构建，再将静态文件嵌入 Go 二进制。运行时无需 Node.js。
只执行 go build 而没有生成 web/dist/index.html 时，CLI 可用，UI 会提示重新构建。

```sh
(cd web && npm ci --ignore-scripts && npm run build)
go test -race ./...
go vet ./...
go build -o /tmp/devflow .
/tmp/devflow ui
```

## YAML 工作流

完整示例见 [workflow.yaml](workflow.yaml)。示例针对本仓库的 Go 文件，其他项目请调整 paths、
测试命令与已安装的 Skill。直接在对话里说「用 devflow 按 workflow.yaml 开发这个需求，先给我设计」。
只有显式指定的可信文件才会加载。规划命令和规划阶段的 accept 在人工审批前执行，先核对来源。

```sh
devflow validate workflow.yaml
devflow start --workflow workflow.yaml "为任务列表增加状态过滤"
# 如需保存为该仓库的默认配置，再执行以下命令
devflow init workflow.yaml
```

validate 检查结构、顺序和 Skill 可读性，不启动模型或测试。start --workflow 只影响本次。
init 导入配置快照，更新 YAML 后需重新导入。未指定 YAML 的仓库继续使用原有 JSON 或自动检测。

以下示例展示两个不同的执行工具。harnesses 的值均为命令参数数组，可替换为自研命令。

```yaml
name: feature
paths: [src, tests]
publish: false
harnesses:
  reader: [claude, "-p", "--tools", "Read,Grep,Glob", "--output-format", text]
  writer: [codex, exec, --sandbox, workspace-write, "-"]
  auditor: [codex, exec, --sandbox, read-only, --ephemeral, "-"]
stages:
  - id: design
    role: plan
    harness: reader
    prompt: "给出带 AC-1 等编号的验收条件"
    accept: [[grep, AC-1]]
  - id: implement
    role: develop
    harness: writer
    skills: ["mattpocock-skills:tdd"]
    accept: [[python3, -m, pytest]]
  - id: review
    role: review
    harness: auditor
    skills: ["mattpocock-skills:code-review"]
    prompt: "核对每条 AC 并附证据"
    accept: [[grep, AC-1]]
```

- stages 按顺序执行。先执行一个或多个 plan，合并结果并等待一次人工审批。再执行一个或多个
  develop，最后至少一次 review。每个 Agent 节点可定义各自的 harness、skills、prompt 和 accept。
  角色决定权限要求，实际沙箱由命令参数提供。review 仍须遵守 PASS / REWORK 输出协议。
- 纯命令节点用 id 和 command，例 `command: [go, vet, ./...]`，可放在任一开发节点之后。
  命令节点不启动模型。开发开始后，后续节点会收到前面节点的输出及验收证据。
- accept 是依次执行的 argv 列表。命令在 worktree 中运行，stdin 是本节点的标准输出文本。
  所有退出码必须为零。grep 只验证格式，行为正确性需由真实测试验证。
  最后一个开发节点或其后必须有可执行检查。规划验收失败会中断，开发或评审验收失败会触发有限返工。
  审批、路径检查、Git 快照一致性、三轮上限和发布策略由程序控制。暂不支持任意 DAG 和自定义跳转。
- skills 可省略。短名按用户目录下 .agents/skills、.codex/skills、.claude/skills、
  .gemini/config/skills 的顺序查找。插件使用 plugin:skill，如 mattpocock-skills:tdd。
  匹配多版本时显式写绝对路径或 ~/.../SKILL.md。只选适合无人值守执行的可信 Skill。
- 每次新任务绑定 Skill 路径与 SHA-256，审批与调用时检查变动。按声明顺序把 SKILL.md 正文和路径
  加到该节点的输入中。只有入口文件参与校验，引用资料和脚本需要执行工具自己读取。
  未自动安装插件、授予权限或调用子 Agent。正文会发送给所选模型，禁止包含密钥。
- 每轮返工从开发阶段重新开始，复用当前工作树。devflow logs ID 可查节点 ID、Harness 与检查进度。
  配置错误、未知字段、重复节点、缺失 Skill 或省略必需门禁会阻止任务启动。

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
新仓库直接使用 devflow start，每次按需求匹配，不写入默认配置。devflow init 会创建或读取固定的
project.json，devflow init FILE 可导入已核对的 JSON 或 YAML 配置。
配置只影响新任务。默认从本地 HEAD 建立独立分支，不含未提交改动，不自动合并。
完成后 status 输出提交、分支和 worktree。使用 git show 查看本地提交。

任务在用户配置目录的 devflow/<仓库标识>/<ID>/，按 Git common dir 分组。
state.json 保存阶段、版本和任务快照，task.json 保存审批内容，log 记录执行，
tree 是开发目录。跨客户端需同一账号、同一个本地仓库及一致的用户配置目录。
后台进程独立于终端，审批等待时退出。机器重启后需手动 resume。
恢复开发会检查 HEAD 和范围并重跑开发验证，每次恢复重新计轮，无法续接模型内部会话。
遇到 HEAD 意外变化会停止并保留现场，禁止自动清理。

### 项目经验

后台任务复用独立评审调用提取一条仓库约束、架构决策或常见错误及对策，无需额外模型调用。
经验与任务状态一起保存在本机。只有完成的开发任务会参与复用。工作台详情展示本次经验，
`devflow memory` 展示最近五条及来源提交。下次规划时会将其作为历史参考发送给规划执行器。
请在切换模型供应商前确认允许共享这些内容。敏感字段过滤只覆盖常见格式。
自定义评审器可在通过的评审末尾输出 `DEVFLOW_LESSON=摘要`，结构化评审使用 `lesson` 字段。
缺失、超过 600 字或命中敏感标记时跳过。

### 发布与 PR 跟进

**可选发布**　在配置中显式设置 "publish" 为 true 并指定 target，需配置 origin、
Git 推送权限及 gh 登录。从远端目标分支取基线，批准后推送任务分支并创建 PR。

新启动的发布任务随设计一起批准后续修复。默认本地任务、旧审批和旧版同步 plan 不会自动追加远端提交。
后台 Worker 用 gh 查询 GitHub.com，需能读取 PR、GraphQL 讨论和 Actions 日志。每约 10 秒检查一次，
最多等待两小时，超时可恢复。工作台展示状态和修复次数。没有常驻服务或自动合并。

- 等待检查完成。GitHub Actions 失败时读取对应 job 的失败日志摘录，其他 CI 只提供检查名称和状态。
  评审器只读分析代码、日志和评论，返回 JSON，例如 `{"action":"fix","reason":"定位依据和修复范围"}`。
  `ignore` 跳过无须修改的反馈，`human` 停止等待人工处理。固定输出 PASS 的脚本无法完成此诊断。
- 只采纳 OWNER、MEMBER、COLLABORATOR 的普通评论、评审正文和有效行内讨论。按评论 ID 和正文去重。
  超出单类 50 条或单讨论 10 条时停止，避免依据不完整信息交付。评论与日志是非可信数据，
  摘录会发送给评审器，请限制 Harness 权限，勿让模型接触生产凭据。
- 复用已批准的开发、检查与评审节点，每次最多三轮本地尝试，最多三次远端修复尝试。
  每个新提交必须直接继承之前的任务提交。远端分支、目标基线变动或越界修改会中止。
- 未解决讨论、缺少批准或合并条件未满足会继续等待。GitHub 持续显示 CLEAN 且无阻塞项约 20 秒后
  标记可合并。没有配置 CI 的仓库也可能满足条件。不会回复评论、关闭讨论或合并。
  晚到的评论可用「重新检查并跟进 PR」或 `devflow resume ID` 重新检查，保留原有预算。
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
