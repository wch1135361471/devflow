import React, { useState, useEffect } from "react";
import Markdown from "react-markdown";
import { ArrowLeft, Check, RotateCcw, Circle, ShieldCheck, LoaderCircle, AlertCircle } from "lucide-react";
import { api, Detail, phase, roles, kinds, progress } from "./api";

type Entry = { time: number; kind: string; id: string };
function duration(ms: number) {
  const n = Math.floor(ms / 1000);
  return n < 60 ? n + "s" : Math.floor(n / 60) + "m " + (n % 60) + "s";
}
export default function Task({
  d,
  project,
  id,
  back,
}: {
  d: Detail;
  project: string;
  id: string;
  back: () => void;
}) {
  const t = d.job.Task;
  const report = t.Report === true;
  const label = report ? "分析报告" : "设计方案";
  const [tab, pick] = useState(label),
    [feedback, input] = useState(""),
    [diff, set] = useState(""),
    [error, warn] = useState(""),
    [busy, wait] = useState(false),
    [clock, tick] = useState(Date.now());
  const events: Entry[] = d.events.split("\n").flatMap((s) => {
    try {
      return [JSON.parse(s)];
    } catch {
      return [];
    }
  });
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const latest = (kind: string, name?: string) =>
    events.findLast((e) => e.kind === kind && (!name || e.id === name));
  const round = latest("round");
  const planning = latest("phase", "planning");
  const asking = d.phase === "awaiting_answer";
  const pending = d.phase === "awaiting_approval";
  useEffect(() => {
    if (tab === "代码差异")
      api("diff", { project, id })
        .then(set)
        .catch((e) => warn(e.message));
  }, [tab, d.phase]);
  useEffect(() => {
    if (pending || asking) pick(label);
  }, [pending, asking]);
  async function action(a: string) {
    if (
      a === "approve" &&
      t.Publish &&
      !confirm(
        "批准 " +
          d.version +
          "？" +
          (t.Publish
            ? "将推送到 " +
              t.Remote +
              " 并创建 PR。" +
              (t.Follow ? "自动跟进 CI 和评审，最多推送三次修复，不合并。" : "")
            : "仅在独立分支创建本地提交。"),
      )
    )
      return;
    wait(true);
    warn("");
    try {
      await api(a, { project, id, version: d.version, value: feedback });
      input("");
      setTimeout(() => wait(false), 2000);
    } catch (e) {
      warn(String(e));
      wait(false);
    }
  }
  const steps = d.stages.map((s) => ({
    id: s.ID,
    role: s.Role || "command",
    info: s.Harness || s.Command?.[0],
  }));
  const pos = steps.findIndex((x) => x.role !== "plan");
  if (pos > 0) steps.splice(pos, 0, { id: "设计审批", role: "gate", info: "人工" });
  return (
    <>
      <div className="inline bar">
        <button onClick={back}>
          <ArrowLeft />
          任务中心
        </button>
        <code>{id}</code>
        <em className={d.phase}>{phase[d.phase]}</em>
        <div className="grow" />
        {round && <small>第 {round.id} 轮</small>}
      </div>
      <h1>{t.Request.split("\n")[0]}</h1>
      <small>
        {kinds[t.Name || ""] || t.Name || "项目流程"} · {t.Base?.slice(0, 8)} ·{" "}
        {report ? "只读" : t.Publish ? "GitHub PR" : "仅本地交付"}
      </small>
      <p className="statusline">{progress(d)}</p>
      {asking && (
        <div className="approval">
          <strong>{t.Question}</strong>
          <textarea
            aria-label="补充需求"
            placeholder="输入你的决定…"
            value={feedback}
            onChange={(e) => input(e.target.value)}
          />
          <button className="primary" disabled={busy || !feedback.trim()} onClick={() => action("answer")}>
            回答并继续设计
          </button>
        </div>
      )}
      {t.Automatic && (
        <details className="chosen">
          <summary>自动配置 · {t.Harnesses.planner?.[0]}</summary>
          {d.stages.map((s) => (
            <p key={s.ID}>
              {roles[s.Role || "command"]} ·{" "}
              {s.Harness ? t.Harnesses[s.Harness]?.[0] : s.Command?.join(" ")} {s.Skills?.join(", ")}
            </p>
          ))}
        </details>
      )}
      {(error || d.job.Error) && <div className="error">{error || d.job.Error}</div>}
      {d.phase === "interrupted" &&
        (t.Steps && d.job.Progress.Round >= 3 ? (
          <p>已达到三轮上限，请根据验收记录调整需求后重新发起。</p>
        ) : (
          <button className="primary" disabled={busy} onClick={() => action("resume")}>
            <RotateCcw />
            恢复任务
          </button>
        ))}
      {d.pr?.startsWith("https://") && (
        <p>
          <a href={d.pr} target="_blank" rel="noreferrer">
            查看 PR
          </a>
          {" · "}
          {d.job.PR.State || "已创建"} · 已尝试修复 {d.job.PR.Attempts} 次
          {d.phase === "completed" && t.Follow && (
            <button disabled={busy} onClick={() => action("resume")}>
              重新检查并跟进 PR
            </button>
          )}
        </p>
      )}
      {d.phase === "completed" && d.job.Lesson && (
        <details className="chosen">
          <summary>项目经验</summary>
          <p>{d.job.Lesson}</p>
        </details>
      )}
      {!report && d.phase === "completed" && (
        <div className="success">
          已交付 · {d.job.Candidate}
          <br />
          {d.tree}{" "}
        </div>
      )}
      <div className="detail">
        <section className="panel timeline">
          <strong>节点进度</strong>
          {steps.map((s) => {
            const gate = s.role === "gate",
              start = gate ? latest("phase", "developing") : latest("stage", s.id);
            const valid =
              start && start.time >= (s.role === "plan" || gate ? planning?.time || 0 : round?.time || 0);
            const end = latest("pass", s.id),
              done =
                d.phase === "completed" ||
                (t.Steps && s.role === "develop" && Number(s.id.slice(1)) <= d.job.Progress.Done) ||
                (valid && (gate || (end && end.time >= start.time)));
            const active = gate ? pending : !done && valid && latest("stage") === start;
            const Icon = done
              ? Check
              : active
                ? gate
                  ? ShieldCheck
                  : d.phase === "interrupted"
                    ? AlertCircle
                    : LoaderCircle
                : Circle;
            return (
              <div key={s.id} className={"step " + (done ? "ok" : active ? "now" : "")}>
                <Icon />
                <div>
                  <b>{s.id}</b>
                  <small>
                    {roles[s.role]} · {s.info}
                  </small>
                </div>
                {!gate && valid && (
                  <small>
                    {duration(
                      Math.max(
                        0,
                        (done
                          ? end?.time || start.time
                          : d.phase === "interrupted"
                            ? latest("stop")?.time || clock
                            : clock) - start.time,
                      ),
                    )}
                  </small>
                )}
              </div>
            );
          })}
        </section>
        <section className="panel content">
          <div className="tabs inline">
            {(report ? [label, "执行日志", "任务配置"] : [label, "执行日志", "代码差异", "任务配置"]).map(
              (n) => (
                <button key={n} className={tab === n ? "active" : ""} onClick={() => pick(n)}>
                  {n}
                </button>
              ),
            )}
          </div>
          {tab === label ? (
            <>
              <div className="request">{t.Request}</div>
              <div className="markdown">
                <Markdown skipHtml components={{ img: () => null }}>
                  {t.Design ||
                    (asking ? "等待你补充需求。" : "正在等待设计产物，可切换至执行日志查看进度。")}
                </Markdown>
                {t.Steps && (
                  <>
                    <h3>
                      开发任务 · {d.job.Progress.Done}/{t.Steps.length}
                    </h3>
                    {t.Steps.map((s, i) => (
                      <p key={i}>
                        <b>
                          {i < d.job.Progress.Done ? "✓ " : ""}T{i + 1}
                        </b>{" "}
                        {s.Title}
                        <small> · {s.Criteria.map((n) => "AC-" + n).join(" / ")}</small>
                      </p>
                    ))}
                    <h3>需求验收</h3>
                    {t.Criteria?.map((c, i) => {
                      const finding = d.job.Progress.Findings?.[i];
                      const status: Record<string, string> = {
                        pass: "通过",
                        fail: "未通过",
                        unverified: "无法验证",
                      };
                      return (
                        <p key={i}>
                          <b>
                            AC-{i + 1} · {finding ? status[finding.Status] : "待验证"}
                          </b>{" "}
                          {c}
                          {finding && <small style={{ display: "block" }}>{finding.Evidence}</small>}
                        </p>
                      );
                    })}
                  </>
                )}
              </div>
            </>
          ) : (
            <pre className={tab === "执行日志" ? "logs" : ""}>
              {tab === "执行日志"
                ? d.log
                : tab === "代码差异"
                  ? diff || "暂无 Git 可见差异"
                  : JSON.stringify(t, null, 2)}
            </pre>
          )}
          {pending && (
            <div className="approval">
              <strong>审批设计 · {d.version}</strong>
              {t.Check?.length && <small>验收命令 · {t.Check.join(" ")}</small>}
              <small>
                允许修改 {t.Paths.join(", ")} ·{" "}
                {t.Publish ? "发布至 " + t.Remote + " → " + t.Target : "只提交到本地任务分支"}
              </small>
              <details>
                <summary>查看执行器与验收命令</summary>
                <pre>{JSON.stringify({ harnesses: t.Harnesses, stages: d.stages }, null, 2)}</pre>
              </details>
              <textarea
                rows={2}
                placeholder="需要修改？在这里写下反馈…"
                value={feedback}
                onChange={(e) => input(e.target.value)}
              />
              <div className="inline">
                <button
                  disabled={!feedback.trim() || busy}
                  className="border"
                  onClick={() => action("reject")}
                >
                  退回修改
                </button>
                <button
                  className="primary"
                  disabled={busy || !!feedback.trim()}
                  onClick={() => action("approve")}
                >
                  <Check />
                  批准并开发
                </button>
              </div>
            </div>
          )}
        </section>
      </div>
    </>
  );
}
