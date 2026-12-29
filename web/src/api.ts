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
    Candidate: string;
    Error: string;
    Task: {
      Branch: string;
      Request: string;
      Design: string;
      Paths: string[];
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
