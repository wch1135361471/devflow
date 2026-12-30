export type Step = {
  id: string;
  role?: string;
  harness?: string;
  skills?: string[];
  prompt?: string;
  command?: string[];
  accept?: string[][];
};
export type Flow = {
  name: string;
  paths: string[];
  publish?: boolean;
  target?: string;
  harnesses: Record<string, string[]>;
  stages: Step[];
};
export type Catalog = { commands: Record<string, string>; skills: Record<string, string> };
export type Summary = {
  ID: string;
  Project: string;
  Title: string;
  Phase: string;
  Updated: number;
  Name: string;
};
export type Detail = {
  version: string;
  phase: string;
  log: string;
  tree: string;
  events: string;
  pr: string;
  stages: {
    ID: string;
    Role: string;
    Harness: string;
    Skills: string[];
    Command: string[];
    Accept: string[][];
  }[];
  job: {
    Progress: {
      Done: number;
      Round: number;
      Findings: { ID: number; Status: string; Evidence: string }[] | null;
    };
    PR: { State: string; Attempts: number };
    Lesson: string;
    Candidate: string;
    Error: string;
    Task: {
      Steps?: { Title: string; Criteria: number[] }[];
      Criteria?: string[];
      Question?: string;
      Automatic?: boolean;
      Report?: boolean;
      Name?: string;
      Check?: string[];
      Branch: string;
      Request: string;
      Design: string;
      Paths: string[];
      Follow?: boolean;
      Publish: boolean;
      Remote: string;
      Target: string;
      Base: string;
      Harnesses: Record<string, string[]>;
    };
  };
};
if (location.hash.length === 65) {
  sessionStorage.setItem("devflow", location.hash.slice(1));
  history.replaceState(null, "", "/");
}
export async function send(path: string, data: object, signal?: AbortSignal) {
  const r = await fetch(path, {
    method: "POST",
    signal,
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer " + sessionStorage.getItem("devflow"),
    },
    body: JSON.stringify(data),
  });
  if (!r.ok) throw Error(await r.text());
  return r;
}
export async function api(action: string, options: object = {}) {
  return (await send("/api", { Action: action, ...options })).json();
}
export const phase: Record<string, string> = {
  planning: "规划中",
  developing: "开发中",
  publishing: "发布中",
  following: "跟进 PR",
  awaiting_answer: "待澄清",
  awaiting_approval: "待审批",
  interrupted: "已中断",
  completed: "已完成",
};
export const roles: Record<string, string> = {
  plan: "设计",
  develop: "开发",
  review: "评审",
  command: "检查",
  gate: "人工审批",
};
export function date(ms: number) {
  return new Date(ms).toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

export const kinds: Record<string, string> = {
  feature: "功能开发",
  bugfix: "问题修复",
  refactor: "代码重构",
  research: "技术调研",
  review: "代码评审",
  configured: "项目已配置流程",
};
export function progress(d: Detail) {
  const t = d.job.Task;
  if (d.phase === "awaiting_answer") return "请补充一项需求细节，回答后会继续设计。";
  if (d.phase === "awaiting_approval") return "设计已就绪，请核对范围和验收条件。";
  if (d.phase === "interrupted") return "任务已中断，请查看错误和执行日志。";
  if (d.phase === "completed") return t.Report ? "报告已生成，未修改项目。" : "执行已完成。";
  if (d.phase === "following") return d.job.PR.State || "正在查询 GitHub 状态…";
  if (d.phase === "publishing") return "正在提交交付结果…";
  if (d.phase === "planning")
    return t.Report ? "正在阅读代码，整理报告…" : "正在阅读源码，整理设计与验收条件…";
  const e = d.events
    .split("\n")
    .reverse()
    .find((x) => x.includes('"kind":"stage"'));
  if (e) {
    try {
      const node = d.stages.find((s) => s.ID === JSON.parse(e).id);
      if (node?.Role === "review") return "正在独立评审代码和验收证据…";
      if (node?.Command?.length && !node.Role) return "正在执行项目检查…";
    } catch {}
  }
  return "正在按批准的设计开发和验证…";
}
