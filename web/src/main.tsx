import React, { useState, useEffect, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import {
  LayoutDashboard,
  ListChecks,
  Workflow,
  FolderGit2,
  Blocks,
  Plus,
  Sun,
  Moon,
  ChevronRight,
  ArrowUpRight,
  ArrowRight,
  SquareTerminal,
  Search,
  RefreshCw,
  CheckCircle2,
  Play,
  ShieldCheck,
  Box,
  Trash2,
  Inbox,
  Settings2,
  X,
  PanelLeft,
} from "lucide-react";
import { api, send, kinds, phase, date, Summary, Detail, Catalog } from "./api";
import "./style.css";
const Editor = lazy(() => import("./editor"));
const Task = lazy(() => import("./task"));
const nav = [
  ["工作台", LayoutDashboard],
  ["任务中心", ListChecks],
  ["工作流", Workflow],
  ["项目管理", FolderGit2],
  ["执行器与技能", Blocks],
] as const;
type Projects = Record<string, { Path: string }>;
type Flows = Record<string, string>;
function App() {
  const [page, go] = useState(0),
    [dark, theme] = useState(localStorage.theme === "dark"),
    [projects, setProjects] = useState<Projects>({}),
    [project, choose] = useState(""),
    [flows, setFlows] = useState<Flows>({}),
    [flow, pick] = useState(""),
    [tasks, list] = useState<Summary[]>([]),
    [id, select] = useState(""),
    [detail, view] = useState<Detail>(),
    [error, warn] = useState(""),
    [busy, wait] = useState(false),
    [live, online] = useState(false),
    [catalog, resources] = useState<Catalog>({ commands: {}, skills: {} }),
    [query, search] = useState(""),
    [filter, only] = useState(""),
    [request, type] = useState(""),
    [path, enter] = useState(""),
    [editing, edit] = useState(""),
    [skill, preview] = useState(""),
    [text, show] = useState(""),
    [menu, toggle] = useState(false);
  const [intent, intend] = useState("");
  const mode = flow.startsWith("@") ? flow.slice(1) : "";
  const custom = mode ? "" : flow;
  useEffect(() => {
    intend("");
    if (!project || custom) return;
    let valid = true;
    const timer = setTimeout(
      () =>
        api("intent", { project, mode, value: request })
          .then((k) => {
            if (valid) intend(k);
          })
          .catch(() => {}),
      180,
    );
    return () => {
      valid = false;
      clearTimeout(timer);
    };
  }, [project, request, flow]);
  const title = (p: string) => projects[p]?.Path.split("/").pop() || "选择项目";
  const group = (s: string) =>
    ["planning", "developing", "publishing", "following"].includes(s) ? "running" : s;
  const visible = tasks.filter((t) =>
    page === 0
      ? t.Project === project
      : (!filter || group(t.Phase) === filter) &&
        [t.Title, t.ID, title(t.Project)].join(" ").toLowerCase().includes(query.toLowerCase()),
  );
  function navigate(n: number) {
    go(n);
    toggle(false);
    search("");
    only("");
    select("");
    view(undefined);
    edit("");
    preview("");
    warn("");
  }
  async function act(fn: () => Promise<unknown>) {
    wait(true);
    warn("");
    try {
      await fn();
    } catch (e) {
      warn((e as Error).message);
    } finally {
      wait(false);
    }
  }
  async function refresh(p?: string) {
    const map: Projects = await api("projects");
    setProjects(map);
    const key = p || localStorage.project;
    choose(map[key] ? key : Object.keys(map)[0] || "");
    resources(await api("resources"));
  }
  useEffect(() => {
    act(() => refresh());
  }, []);
  useEffect(() => {
    localStorage.theme = dark ? "dark" : "light";
    document.documentElement.classList.toggle("dark", dark);
  }, [dark]);
  useEffect(() => {
    let ignore = false;
    pick("");
    setFlows({});
    if (project) {
      localStorage.project = project;
      api("flows", { project })
        .then((f) => {
          if (!ignore) setFlows(f);
        })
        .catch((e) => warn(e.message));
    }
    return () => {
      ignore = true;
    };
  }, [project]);
  useEffect(() => {
    const controller = new AbortController();
    async function stream() {
      try {
        const r = await send("/events", { project, id }, controller.signal);
        const reader = r.body!.pipeThrough(new TextDecoderStream()).getReader();
        let pending = "";
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          pending += value;
          const frames = pending.split("\n\n");
          pending = frames.pop()!;
          for (const f of frames) {
            if (controller.signal.aborted) return;
            const data = JSON.parse(f.slice(6));
            online(true);
            list(data.tasks);
            view(data.detail);
            if (data.error) warn(data.error);
          }
        }
      } catch (e) {
        if (!controller.signal.aborted) warn((e as Error).message);
      }
      if (!controller.signal.aborted) {
        online(false);
        setTimeout(() => {
          if (!controller.signal.aborted) stream();
        }, 3500);
      }
    }
    stream();
    return () => controller.abort();
  }, [project, id]);
  const projectSelect = (
    <select
      aria-label="当前项目"
      value={project}
      onChange={(e) => {
        choose(e.target.value);
        pick("");
        setFlows({});
      }}
      disabled={!project || !!id || !!editing}
    >
      {!project && <option>未添加项目</option>}
      {Object.entries(projects).map(([p, v]) => (
        <option value={p} key={p} title={v.Path}>
          {title(p)}
        </option>
      ))}
    </select>
  );
  function open(p: string, i: string) {
    navigate(5);
    choose(p);
    select(i);
  }
  function start() {
    if (!request.trim() || busy) return;
    act(async () => {
      const task = await api("start", {
        project,
        value: request,
        mode,
        flow: custom,
        version: flows[custom],
      });
      type("");
      pick("");
      open(project, task);
    });
  }
  const empty = (
    <div className="empty">
      <Inbox size={31} />
      <strong>{page === 1 && (filter || query) ? "未找到匹配的任务" : "还没有任务"}</strong>
      <span>
        {page === 0 ? "提交上方需求后，可在这里查看执行进度。" : "调整筛选条件，或在工作台发起新任务。"}
      </span>
    </div>
  );
  const rows = (
    <section className="table">
      <div className="row heading">
        <span>任务</span>
        <span>所属项目</span>
        <span>状态</span>
        <span>更新时间</span>
        <i />
      </div>
      {visible.length
        ? visible.slice(0, page === 0 ? 6 : undefined).map((t) => (
            <button className="row" key={t.Project + t.ID} onClick={() => open(t.Project, t.ID)}>
              <span>
                <b>{t.Title}</b>
                <small>
                  {t.ID} · {kinds[t.Name] || t.Name || "项目流程"}
                </small>
              </span>
              <span>{title(t.Project)}</span>
              <span>
                <em className={group(t.Phase)}>{phase[t.Phase]}</em>
              </span>
              <time>{date(t.Updated)}</time>
              <ChevronRight />
            </button>
          ))
        : empty}
    </section>
  );
  const picker = (
    <div className="picker">
      <FolderGit2 />
      {projectSelect}
    </div>
  );
  function editor(name: string) {
    edit(name || "+");
    go(2);
  }
  const add = (
    <button className="primary" onClick={() => navigate(3)}>
      <Plus />
      添加项目
    </button>
  );
  return (
    <div className={menu ? "app menu" : "app"}>
      <aside>
        <div className="brand">
          <svg width="32" height="32" viewBox="0 0 32 32" fill="none">
            <path d="M4 8h10l6 8-6 8H4l6-8z" fill="#5361ef" />
            <path d="M16 4h8l8 12-8 12h-8l8-12z" fill="#858cfb" />
          </svg>
          DevFlow
          <button className="mobile" onClick={() => toggle(false)}>
            <X />
          </button>
        </div>
        <label>工作空间</label>
        {nav.slice(0, 3).map(([name, I], i) => (
          <button
            key={i}
            className={page === i || (page === 5 && i === 1) ? "active" : ""}
            onClick={() => navigate(i)}
          >
            <I />
            {name}
            {i === 1 && tasks.some((t) => ["awaiting_answer", "awaiting_approval"].includes(t.Phase)) && (
              <small>
                {tasks.filter((t) => ["awaiting_answer", "awaiting_approval"].includes(t.Phase)).length}
              </small>
            )}
          </button>
        ))}
        <div className="sideSettings">
          <label>设置</label>
          <button className={page === 3 ? "active" : ""} onClick={() => navigate(3)}>
            <FolderGit2 />
            项目管理
          </button>
          <button className={page === 4 ? "active" : ""} onClick={() => navigate(4)}>
            <Blocks />
            执行器与技能
          </button>
        </div>
        <div className="foot">
          <div>
            <i className={live ? "dot" : "dot off"} />
            {live ? "本地服务已连接" : "等待服务连接"}
          </div>
          <small>DevFlow · Local</small>
        </div>
      </aside>
      <main>
        <header>
          <button className="mobile" onClick={() => toggle(true)}>
            <PanelLeft />
          </button>
          <span>DevFlow</span>
          <ChevronRight />
          <b>{page === 5 ? "任务详情" : nav[page][0]}</b>
          <div className="grow" />
          {picker}
          <button title="切换主题" onClick={() => theme(!dark)}>
            {dark ? <Sun /> : <Moon />}
          </button>
        </header>
        <article className={editing ? "wide" : ""}>
          {error && (
            <div className="error">
              {error}
              <button onClick={() => warn("")}>
                <X />
              </button>
            </div>
          )}
          {page === 0 && (
            <>
              <div className="intro">
                <h1>今天想做什么？</h1>
                <p>描述需求，DevFlow 会自动选择流程和工具。修改代码前，先由你审批设计。</p>
              </div>
              <section className="composer">
                <textarea
                  aria-label="需求"
                  placeholder="描述你想实现的功能，或粘贴要修复的问题…"
                  value={request}
                  onChange={(e) => type(e.target.value)}
                  onKeyDown={(e) => {
                    if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && project) start();
                  }}
                />
                <div className="inline actions">
                  {picker}
                  <div className="picker">
                    <Workflow />
                    <select aria-label="工作流" value={flow} onChange={(e) => pick(e.target.value)}>
                      <option value="">{intent === "configured" ? "项目默认流程" : "自动选择流程"}</option>
                      <optgroup label="内置流程">
                        <option value="@auto">自动匹配 · 仅本地</option>
                        {Object.entries(kinds)
                          .filter(([k]) => k !== "configured")
                          .map(([k, n]) => (
                            <option key={k} value={"@" + k}>
                              {n}
                            </option>
                          ))}
                      </optgroup>
                      {Object.keys(flows).length > 0 && (
                        <optgroup label="自定义">
                          {Object.keys(flows).map((k) => (
                            <option value={k} key={k}>
                              {k}
                            </option>
                          ))}
                        </optgroup>
                      )}
                    </select>
                  </div>
                  <div className="grow" />
                  {project ? (
                    <button disabled={busy || !request.trim()} className="primary" onClick={start}>
                      {["review", "research"].includes(intent) ? "生成报告" : "开始任务"} <ArrowUpRight />
                    </button>
                  ) : (
                    add
                  )}
                </div>
              </section>
              {request.trim() && intent && (
                <div className="hint">
                  {kinds[intent]} ·{" "}
                  {intent === "configured"
                    ? "沿用项目配置"
                    : ["review", "research"].includes(intent)
                      ? "只读，不提交代码"
                      : "先审设计，再开发 · 本地提交"}
                </div>
              )}
              {visible.length === 0 && (
                <div className="examples">
                  {["添加用户列表筛选", "修复重复提交问题", "评审一下最近提交"].map((q) => (
                    <button key={q} onClick={() => type(q)}>
                      {q}
                    </button>
                  ))}
                </div>
              )}
              {["awaiting_answer", "awaiting_approval", "interrupted", "running", "completed"].map(
                (key, i) => {
                  const ts = visible.filter((t) => group(t.Phase) === key);
                  if (!ts.length) return null;
                  return (
                    <section key={key} className="queue">
                      <div className="between">
                        <h2>
                          {["待你澄清", "待你审批", "需要处理", "正在进行", "最近完成"][i]}{" "}
                          <span>{ts.length}</span>
                        </h2>
                        <button
                          onClick={() => {
                            navigate(1);
                            only(key);
                          }}
                        >
                          查看全部 <ArrowRight />
                        </button>
                      </div>
                      <div className="table">
                        {ts.slice(0, 5).map((t) => (
                          <button className="workitem" key={t.ID} onClick={() => open(t.Project, t.ID)}>
                            <em className={key}>{phase[t.Phase]}</em>
                            <div className="grow">
                              <b>{t.Title}</b>
                              <small>
                                {kinds[t.Name] || t.Name || "项目流程"} · {t.ID}
                              </small>
                            </div>
                            <time>{date(t.Updated)}</time>
                            <strong>
                              {["回答问题", "审阅设计", "查看原因", "查看进度", "查看结果"][i]}
                              <ChevronRight />
                            </strong>
                          </button>
                        ))}
                      </div>
                    </section>
                  );
                },
              )}
              {!visible.length && (
                <div className="welcome">
                  <div>
                    <SquareTerminal />
                    描述需求
                  </div>
                  <ChevronRight />
                  <div>
                    <ShieldCheck />
                    审批设计
                  </div>
                  <ChevronRight />
                  <div>
                    <CheckCircle2 />
                    查看交付
                  </div>
                </div>
              )}
              <button className="advanced" onClick={() => navigate(2)}>
                <Settings2 />
                高级工作流设置
              </button>
            </>
          )}
          {page === 1 && (
            <>
              <h1>任务中心</h1>
              <div className="inline bar">
                <div className="picker grow">
                  <Search />
                  <input
                    placeholder="搜索任务、项目或 ID"
                    value={query}
                    onChange={(e) => search(e.target.value)}
                  />
                </div>
                <select value={filter} onChange={(e) => only(e.target.value)}>
                  <option value="">全部状态</option>
                  <option value="running">执行中</option>
                  {["awaiting_answer", "awaiting_approval", "completed", "interrupted"].map((f) => (
                    <option key={f} value={f}>
                      {phase[f]}
                    </option>
                  ))}
                </select>
              </div>
              {rows}
            </>
          )}
          {page === 2 && !editing && (
            <>
              <div className="between">
                <h1>工作流</h1>
                {project ? (
                  <button className="primary" onClick={() => editor("")}>
                    <Plus />
                    新建工作流
                  </button>
                ) : (
                  add
                )}
              </div>
              <section className="cards">
                {Object.entries(flows).map(([key, value]) => (
                  <section className="panel" key={key}>
                    <div className="between">
                      <strong>
                        <Workflow />
                        {key}
                      </strong>
                      <button
                        title="删除工作流"
                        onClick={() => {
                          if (confirm("删除 " + key + "？已有任务不受影响。"))
                            act(async () => {
                              await api("remove", { project, flow: key, version: value });
                              setFlows(await api("flows", { project }));
                            });
                        }}
                      >
                        <Trash2 />
                      </button>
                    </div>
                    <pre>{value.slice(0, 250)}</pre>
                    <div className="between">
                      <button
                        onClick={() => {
                          navigate(0);
                          pick(key);
                        }}
                      >
                        <Play />
                        使用
                      </button>
                      <button className="border" onClick={() => editor(key)}>
                        编辑工作流
                        <ArrowRight />
                      </button>
                    </div>
                  </section>
                ))}
                {project && (
                  <button className="blank" onClick={() => editor("")}>
                    <Plus />
                    从项目模板创建或导入 YAML
                  </button>
                )}
              </section>
            </>
          )}
          <Suspense fallback={<p>加载中…</p>}>
            {editing && (
              <Editor
                key={editing}
                project={project}
                raw={flows[editing]}
                catalog={catalog}
                close={() => edit("")}
                saved={async (name) => {
                  setFlows(await api("flows", { project }));
                  edit("");
                  pick(name);
                }}
              />
            )}
            {page === 5 && detail && (
              <Task key={id} d={detail} id={id} project={project} back={() => navigate(1)} />
            )}
          </Suspense>
          {page === 3 && (
            <>
              <h1>项目管理</h1>
              <form
                className="inline bar"
                onSubmit={(e) => {
                  e.preventDefault();
                  act(async () => {
                    const p = await api("add", { value: path });
                    enter("");
                    await refresh(p);
                  });
                }}
              >
                <input
                  className="grow"
                  required
                  placeholder="本地 Git 仓库绝对路径"
                  value={path}
                  onChange={(e) => enter(e.target.value)}
                />
                <button className="primary" disabled={!path.trim() || busy}>
                  <Plus />
                  添加项目
                </button>
              </form>
              {Object.entries(projects).map(([p, v]) => (
                <section className="panel between" key={p}>
                  <div>
                    <strong>
                      <FolderGit2 />
                      {title(p)}
                    </strong>
                    <small>{v.Path}</small>
                  </div>
                  <div className="inline">
                    <button
                      onClick={() => {
                        choose(p);
                        navigate(0);
                      }}
                    >
                      进入项目
                      <ArrowRight />
                    </button>
                    <button
                      title="移出列表"
                      onClick={() => {
                        if (confirm("仅从列表移除，不删除文件和任务。"))
                          act(async () => {
                            await api("forget", { project: p });
                            await refresh();
                          });
                      }}
                    >
                      <Trash2 />
                    </button>
                  </div>
                </section>
              ))}
            </>
          )}
          {page === 4 && (
            <>
              <div className="between">
                <h1>执行器与技能</h1>
                <button onClick={() => act(() => refresh(project))}>
                  <RefreshCw />
                  重新扫描
                </button>
              </div>
              <h2>本机命令</h2>
              <div className="cards">
                {Object.entries(catalog.commands).map(([name, p]) => (
                  <section key={name} className="panel">
                    <strong>
                      <SquareTerminal />
                      {name}
                    </strong>
                    <small>{p || "未在 PATH 中找到"}</small>
                  </section>
                ))}
              </div>
              <div className="between">
                <h2>Skills · {Object.keys(catalog.skills).length}</h2>
                <input placeholder="搜索技能" value={query} onChange={(e) => search(e.target.value)} />
              </div>
              {skill && (
                <section className="panel">
                  <div className="between">
                    <strong>{skill}</strong>
                    <button onClick={() => preview("")}>
                      <X />
                    </button>
                  </div>
                  <pre>{text}</pre>
                </section>
              )}
              {Object.entries(catalog.skills)
                .filter(([n]) => n.toLowerCase().includes(query.toLowerCase()))
                .map(([n, p]) => (
                  <button
                    key={n}
                    className="skill"
                    onClick={() =>
                      act(async () => {
                        show(await api("skill", { value: n }));
                        preview(n);
                        document.querySelector(".cards + .between")?.scrollIntoView();
                      })
                    }
                  >
                    <Box />
                    {n}
                    <small>{p}</small>
                    <ChevronRight />
                  </button>
                ))}
            </>
          )}
        </article>
      </main>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
