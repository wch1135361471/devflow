import React, { useEffect, useState } from "react";
import { ReactFlow, Background, Controls, MarkerType } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import {
  ArrowLeft,
  ArrowUp,
  ArrowDown,
  Check,
  Code2,
  Download,
  Upload,
  Plus,
  Trash2,
  Workflow,
  ShieldCheck,
  Terminal,
  FileText,
  Settings2,
} from "lucide-react";
import YAML from "yaml";
import { api, Catalog, Flow, Step, roles } from "./api";

const presets: Record<string, string[]> = {
  "codex-read": ["codex", "exec", "--sandbox", "read-only", "--ephemeral", "-"],
  "codex-write": ["codex", "exec", "--sandbox", "workspace-write", "-"],
  "claude-read": ["claude", "-p", "--tools", "Read,Grep,Glob", "--output-format", "text"],
  "claude-write": [
    "claude",
    "-p",
    "--permission-mode",
    "acceptEdits",
    "--tools",
    "Read,Grep,Glob,Edit,Write",
  ],
};
function parse(raw: string): Flow {
  const f = YAML.parse(raw);
  if (
    !f?.paths?.every?.((p: unknown) => typeof p === "string") ||
    !f?.harnesses ||
    !Object.values(f.harnesses).every((v) => Array.isArray(v) && v.every((k) => typeof k === "string"))
  )
    throw Error("请检查路径与执行器命令");
  if (!Array.isArray(f?.stages) || !f.harnesses || !Array.isArray(f.paths) || typeof f.name !== "string")
    throw Error("请填写 name、paths、harnesses 和 stages");
  if (
    !f.stages.every(
      (s: Step) =>
        s &&
        typeof s.id === "string" &&
        (!s.skills || (Array.isArray(s.skills) && s.skills.every((v) => typeof v === "string"))) &&
        (!s.command || Array.isArray(s.command)),
    )
  )
    throw Error("请检查节点结构");
  return f;
}
function Args({
  value,
  onChange,
  multi = false,
}: {
  value: unknown;
  onChange: (v: any) => void;
  multi?: boolean;
}) {
  const [buf, set] = useState(JSON.stringify(value || []));
  let ok = false;
  try {
    const a = JSON.parse(buf);
    ok =
      Array.isArray(a) &&
      a.every((x) =>
        multi ? Array.isArray(x) && x.every((i) => typeof i === "string") : typeof x === "string",
      );
  } catch {}
  return (
    <>
      <textarea
        rows={multi ? 4 : 2}
        className="mono"
        required
        value={buf}
        onChange={(e) => {
          const el = e.target;
          set(el.value);
          el.setCustomValidity("参数需为 JSON 数组");
          try {
            const a = JSON.parse(el.value);
            if (
              Array.isArray(a) &&
              a.every((x) =>
                multi ? Array.isArray(x) && x.every((i) => typeof i === "string") : typeof x === "string",
              )
            ) {
              el.setCustomValidity("");
              onChange(a);
            }
          } catch {}
        }}
      />
      {!ok && <small className="bad">请填写{multi ? "二维" : ""} JSON 字符串数组</small>}
    </>
  );
}
export default function Editor({
  raw,
  project,
  catalog,
  close,
  saved,
}: {
  raw?: string;
  project: string;
  catalog: Catalog;
  close: () => void;
  saved: (name: string) => Promise<void>;
}) {
  const [f, set] = useState<Flow>(),
    [index, pick] = useState(0),
    [code, mode] = useState(false),
    [yaml, edit] = useState(""),
    [message, tell] = useState(""),
    [newName, name] = useState(""),
    [settings, config] = useState(false),
    [search, find] = useState(""),
    [working, busy] = useState(false);
  function load(text: string) {
    edit(text);
    try {
      set(parse(text));
      config(false);
      mode(false);
      pick(0);
      tell("");
    } catch (e) {
      tell(String(e));
      mode(true);
    }
  }
  useEffect(() => {
    if (raw) load(raw);
    else
      api("template", { project })
        .then(load)
        .catch((e) => tell(String(e)));
  }, []);
  const selected = f?.stages[index];
  const names = Object.keys(f?.harnesses || {});
  function change(p: Partial<Flow>) {
    tell("");
    set({ ...f!, ...p });
  }
  function apply(p: Partial<Step>) {
    change({ stages: f!.stages.map((s, i) => (i === index ? { ...s, ...p } : s)) });
  }
  function rearrange(to: number) {
    const a = f!.stages.slice();
    const [s] = a.splice(index, 1);
    if (to >= 0) a.splice(to, 0, s);
    change({ stages: a });
    pick(Math.max(0, to));
  }
  function add(role: string) {
    const a = f!.stages.slice();
    let n = a.length + 1;
    while (a.some((s) => s.id === role + n)) n++;
    const s: Step = { id: role + n };
    if (role === "command") s.command = ["go", "test", "./..."];
    else {
      s.role = role;
      s.harness = a.find((x) => x.role === role)?.harness || names[0];
    }
    const to =
      role === "plan"
        ? a.filter((x) => x.role === "plan").length
        : role === "develop"
          ? a.findLastIndex((x) => ["plan", "develop"].includes(x.role || "")) + 1
          : a.length;
    a.splice(to, 0, s);
    change({ stages: a });
    pick(to);
    config(false);
  }
  const text = () => (code ? yaml : YAML.stringify(f, { lineWidth: 100 }));
  async function submit(save: boolean) {
    if (document.querySelector(".editor textarea:invalid")) {
      tell("请修正参数格式");
      return;
    }
    busy(true);
    try {
      const value = text(),
        data = parse(value);
      const version = raw && parse(raw).name === data.name ? raw : "";
      const result = await api(save ? "save" : "validate", { value, version, project });
      if (save) await saved(result);
      else tell("校验通过 · 节点顺序和 Skill 已核对");
    } catch (e) {
      tell(String(e));
    } finally {
      busy(false);
    }
  }
  const items = (f?.stages || []).map((s, i) => ({ s, i }));
  const gate = items.findIndex((x) => x.s.role !== "plan");
  if (gate > 0) items.splice(gate, 0, { i: -1, s: { id: "人工审批", role: "gate" } });
  const nodes = items.map(({ s, i }, pos) => {
    const role = s.role || "command";
    const Icon =
      role === "gate"
        ? ShieldCheck
        : role === "plan"
          ? FileText
          : role === "command"
            ? Terminal
            : role === "review"
              ? Check
              : Code2;
    return {
      id: String(i),
      position: { x: 0, y: pos * 105 },
      className: "stage " + role + (i === index && !settings ? " selected" : ""),
      data: {
        label: (
          <div className="inline">
            <Icon />
            <div>
              <b>{s.id}</b>
              <small>
                {i === -1 ? "固定 · 审批后开发" : roles[role] + " · " + (s.harness || s.command?.[0] || "")}
              </small>
            </div>
          </div>
        ),
      },
    };
  });
  return (
    <>
      <div className="between toolbar">
        <div className="inline">
          <button onClick={close}>
            <ArrowLeft />
          </button>
          <h2>{raw ? "编辑工作流" : "新建工作流"}</h2>
        </div>
        <div className="inline">
          <label className="btn" title="导入 YAML">
            <Upload />
            <input
              type="file"
              hidden
              accept=".yaml,.yml"
              onChange={(e) =>
                e.target.files?.[0]?.text().then((t) => {
                  edit(t);
                  mode(true);
                })
              }
            />
          </label>
          <button
            title="导出 YAML"
            onClick={() => {
              const a = document.createElement("a");
              a.href = URL.createObjectURL(new Blob([text()]));
              a.download = (f?.name || "workflow") + ".yaml";
              a.click();
              URL.revokeObjectURL(a.href);
            }}
          >
            <Download />
          </button>
          <button
            onClick={() => {
              if (code) load(yaml);
              else {
                edit(text());
                mode(true);
              }
            }}
          >
            {code ? (
              <>
                <Workflow />
                画布
              </>
            ) : (
              <>
                <Code2 />
                YAML
              </>
            )}
          </button>
          <button disabled={working} className="border" onClick={() => submit(false)}>
            校验
          </button>
          <button disabled={working} className="primary" onClick={() => submit(true)}>
            保存工作流
          </button>
        </div>
      </div>
      {message && <div className={message.startsWith("校验") ? "success" : "error"}>{message}</div>}
      {code ? (
        <textarea
          className="yaml mono"
          value={yaml}
          onChange={(e) => edit(e.target.value)}
          spellCheck={false}
        />
      ) : (
        f && (
          <div className="editor">
            <div className="canvas">
              <div className="inline bar">
                <button className="border" onClick={() => config(!settings)}>
                  <Settings2 />
                  流程设置
                </button>
                <select aria-label="添加节点" value="" onChange={(e) => add(e.target.value)}>
                  <option disabled value="">
                    ＋ 添加节点
                  </option>
                  {["plan", "develop", "command", "review"].map((k) => (
                    <option key={k} value={k}>
                      {roles[k]}
                    </option>
                  ))}
                </select>
              </div>
              <ReactFlow
                key={nodes.length}
                nodes={nodes}
                edges={nodes.slice(1).map((n, i) => ({
                  id: n.id,
                  source: nodes[i].id,
                  target: n.id,
                  markerEnd: { type: MarkerType.ArrowClosed },
                  style: { stroke: "#8691b4", strokeWidth: 1.6 },
                }))}
                fitView
                fitViewOptions={{ padding: 0.2, maxZoom: 1.2 }}
                nodesDraggable={false}
                nodesConnectable={false}
                deleteKeyCode={null}
                onNodeClick={(_, n) => {
                  if (n.id !== "-1") {
                    pick(Number(n.id));
                    config(false);
                    find("");
                  }
                }}
              >
                <Background gap={18} color="#afbad555" />
                <Controls showInteractive={false} />
              </ReactFlow>
            </div>
            <div className="props">
              <div className="inline tabs">
                <button className={!settings ? "active" : ""} onClick={() => config(false)}>
                  节点配置
                </button>
                <button className={settings ? "active" : ""} onClick={() => config(true)}>
                  流程与执行器
                </button>
              </div>
              {settings || !selected ? (
                <>
                  <label>工作流名称 · 保存为新名称可复制</label>
                  <input value={f.name} onChange={(e) => change({ name: e.target.value })} />
                  <label>允许修改的路径 · 每行一项</label>
                  <textarea
                    rows={4}
                    value={(f.paths || []).join("\n")}
                    onChange={(e) => change({ paths: e.target.value.split("\n") })}
                  />
                  <label className="inline">
                    <input
                      type="checkbox"
                      checked={!!f.publish}
                      onChange={(e) => change({ publish: e.target.checked })}
                    />
                    审批后推送并创建 GitHub PR
                  </label>
                  {f.publish && (
                    <input
                      placeholder="目标分支"
                      value={f.target || ""}
                      onChange={(e) => change({ target: e.target.value })}
                    />
                  )}
                  <h3>Harness 命令</h3>
                  {names.map((k) => (
                    <div key={k}>
                      <div className="between">
                        <b>{k}</b>
                        <button
                          disabled={f.stages.some((s) => s.harness === k)}
                          onClick={() => {
                            const h = { ...f.harnesses };
                            delete h[k];
                            change({ harnesses: h });
                          }}
                        >
                          <Trash2 />
                        </button>
                      </div>
                      <Args
                        value={f.harnesses[k]}
                        onChange={(v) => change({ harnesses: { ...f.harnesses, [k]: v } })}
                      />
                    </div>
                  ))}
                  <label>添加预设或自定义命令</label>
                  <div className="inline">
                    <input
                      list="presets"
                      value={newName}
                      onChange={(e) => name(e.target.value)}
                      placeholder="执行器标识"
                    />
                    <datalist id="presets">
                      {Object.keys(presets).map((k) => (
                        <option key={k}>{k}</option>
                      ))}
                    </datalist>
                    <button
                      className="border"
                      disabled={!newName || newName in f.harnesses}
                      onClick={() => {
                        change({ harnesses: { ...f.harnesses, [newName]: presets[newName] || [newName] } });
                        name("");
                      }}
                    >
                      <Plus />
                    </button>
                  </div>
                </>
              ) : (
                <div key={index + ":" + selected.role}>
                  <div className="between">
                    <strong>{roles[selected.role || "command"]}节点</strong>
                    <div className="inline">
                      <button title="上移" disabled={!index} onClick={() => rearrange(index - 1)}>
                        <ArrowUp />
                      </button>
                      <button
                        title="下移"
                        disabled={index === f.stages.length - 1}
                        onClick={() => rearrange(index + 1)}
                      >
                        <ArrowDown />
                      </button>
                      <button title="删除节点" onClick={() => rearrange(-1)}>
                        <Trash2 />
                      </button>
                    </div>
                  </div>
                  <label>节点 ID</label>
                  <input value={selected.id} onChange={(e) => apply({ id: e.target.value })} />
                  {selected.role ? (
                    <>
                      <label>Harness</label>
                      <select
                        value={selected.harness || ""}
                        onChange={(e) => apply({ harness: e.target.value })}
                      >
                        {names.map((k) => (
                          <option key={k} value={k}>
                            {k} · {f.harnesses[k]?.[0]}
                          </option>
                        ))}
                      </select>
                      <label>技能 · Skills</label>
                      <div className="chips">
                        {(selected.skills || []).map((n) => (
                          <button
                            key={n}
                            onClick={() => apply({ skills: selected.skills?.filter((x) => x !== n) })}
                          >
                            {n} ×
                          </button>
                        ))}
                      </div>
                      <input
                        placeholder="搜索本机技能"
                        value={search}
                        onChange={(e) => find(e.target.value)}
                      />
                      <select
                        aria-label="添加技能"
                        value=""
                        onChange={(e) => {
                          apply({ skills: [...(selected.skills || []), e.target.value] });
                          find("");
                        }}
                      >
                        <option disabled value="">
                          选择技能…
                        </option>
                        {Object.keys(catalog.skills)
                          .filter(
                            (k) =>
                              !selected.skills?.includes(k) &&
                              k.toLowerCase().includes(search.toLowerCase()),
                          )
                          .map((k) => (
                            <option key={k}>{k}</option>
                          ))}
                      </select>
                      <label>补充指令</label>
                      <textarea
                        rows={4}
                        value={selected.prompt || ""}
                        onChange={(e) => apply({ prompt: e.target.value })}
                      />
                    </>
                  ) : (
                    <>
                      <label>命令参数</label>
                      <Args value={selected.command} onChange={(v) => apply({ command: v })} />
                    </>
                  )}
                  <label>验收命令 · JSON 数组</label>
                  <Args multi value={selected.accept} onChange={(v) => apply({ accept: v })} />
                  <small>例如 [["go","test","./..."]]，按顺序检查退出码。</small>
                </div>
              )}
            </div>
          </div>
        )
      )}
    </>
  );
}
