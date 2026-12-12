// SPDX-License-Identifier: AGPL-3.0-or-later
// The machine a server runs on, now: processor, memory, disk, network,
// how long it has run. Asked every few seconds while it is shown.

import { useEffect, useState } from "react";
import { ApiError, api, type SystemView } from "./api";
import * as fmt from "./format";
import { Bar, useLang } from "./ui";

const every = 3000;

export function MachineCard({ serverId }: { serverId: string }) {
  const { lang, t } = useLang();
  const [sys, setSys] = useState<SystemView | null>(null);
  const [old, setOld] = useState(false);

  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const ask = async () => {
      if (document.visibilityState === "visible") {
        try {
          const s = await api.system(serverId);
          if (live) setSys(s);
        } catch (e) {
          if (e instanceof ApiError && e.status === 404) {
            if (live) setOld(true);
            return; // an older server: it has no such figures
          }
        }
      }
      if (live) timer = setTimeout(ask, every);
    };
    ask();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [serverId]);

  if (old) return <p className="note small">{t("olderServer", { v: "v0.26.0" })}</p>;
  if (!sys) return null;
  const share = (used: number, total: number) => (total > 0 ? Math.min(100, (used / total) * 100) : 0);
  const pct = (v: number) => `${fmt.number(lang, v)}${lang === "fa" ? "٪" : "%"}`;
  const up = (s: number) => {
    const u = fmt.uptime(s);
    const n = (v: number) => fmt.number(lang, v);
    if (u.d > 0) return t("upDays", { d: n(u.d), h: n(u.h) });
    if (u.h > 0) return t("upHours", { h: n(u.h), m: n(u.m) });
    return t("upMinutes", { m: n(u.m) });
  };
  return (
    <section className="group machine" aria-label={t("machine")}>
      <div className="gauges">
        <Gauge label={t("cpu")} value={sys.cpu} text={pct(sys.cpu)} />
        <Gauge label={t("memory")} value={share(sys.memory.used, sys.memory.total)} text={pct(share(sys.memory.used, sys.memory.total))} />
        <Gauge label={t("disk")} value={share(sys.disk.used, sys.disk.total)} text={pct(share(sys.disk.used, sys.disk.total))} />
      </div>
      <dl className="facts">
        <div>
          <dt>{t("netDown")}</dt>
          <dd>{fmt.bytes(lang, sys.net.recv_rate)}</dd>
        </div>
        <div>
          <dt>{t("netUp")}</dt>
          <dd>{fmt.bytes(lang, sys.net.send_rate)}</dd>
        </div>
        <div>
          <dt>{t("memoryOf")}</dt>
          <dd>{fmt.pair(lang, sys.memory.used, sys.memory.total, t("of"))}</dd>
        </div>
        <div>
          <dt>{t("diskOf")}</dt>
          <dd>{fmt.pair(lang, sys.disk.used, sys.disk.total, t("of"))}</dd>
        </div>
        <div>
          <dt>{t("machineUp")}</dt>
          <dd>{up(sys.uptime)}</dd>
        </div>
        <div>
          <dt>{t("serverUp")}</dt>
          <dd>{up(sys.process.uptime)}</dd>
        </div>
      </dl>
    </section>
  );
}

function Gauge(props: { label: string; value: number; text: string }) {
  const level = props.value >= 90 ? "bad" : props.value >= 75 ? "warn" : undefined;
  return (
    <div className="gauge" data-level={level} role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(props.value)} aria-label={props.label}>
      <span className="label">{props.label}</span>
      <strong>{props.text}</strong>
      <Bar share={props.value / 100} level={level} />
    </div>
  );
}
