// SPDX-License-Identifier: AGPL-3.0-or-later
// The machine a server runs on, now: processors, memory, disk, network,
// load, how long it has run. Asked every few seconds while it is shown.

import { useEffect, useState } from "react";
import { ApiError, api, type SystemView } from "./api";
import * as fmt from "./format";
import { useLang } from "./ui";

const every = 3000;

export function SystemCard({ serverId }: { serverId: string }) {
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

  if (old) return <p className="note">{t("olderServer", { v: "v0.26.0" })}</p>;
  if (!sys) return null;
  const share = (used: number, total: number) => (total > 0 ? Math.min(100, (used / total) * 100) : 0);
  const n = (v: number, d = 0) => fmt.number(lang, v, d);
  return (
    <section className="system" aria-label={t("machine")}>
      <Gauge label={t("cpu")} value={sys.cpu} text={`${n(sys.cpu, 1)}${lang === "fa" ? "٪" : "%"}`} sub={t("cores", { n: n(sys.cores) })} />
      <Gauge
        label={t("memory")}
        value={share(sys.memory.used, sys.memory.total)}
        text={`${n(share(sys.memory.used, sys.memory.total))}${lang === "fa" ? "٪" : "%"}`}
        sub={`${fmt.bytes(lang, sys.memory.used)} / ${fmt.bytes(lang, sys.memory.total)}`}
      />
      <Gauge
        label={t("disk")}
        value={share(sys.disk.used, sys.disk.total)}
        text={`${n(share(sys.disk.used, sys.disk.total))}${lang === "fa" ? "٪" : "%"}`}
        sub={`${fmt.bytes(lang, sys.disk.used)} / ${fmt.bytes(lang, sys.disk.total)}`}
      />
      {sys.swap.total > 0 && (
        <Gauge
          label={t("swap")}
          value={share(sys.swap.used, sys.swap.total)}
          text={`${n(share(sys.swap.used, sys.swap.total))}${lang === "fa" ? "٪" : "%"}`}
          sub={`${fmt.bytes(lang, sys.swap.used)} / ${fmt.bytes(lang, sys.swap.total)}`}
        />
      )}
      <dl className="system-facts">
        <div>
          <dt>{t("netNow")}</dt>
          <dd>
            <span>↓ {fmt.bytes(lang, sys.net.recv_rate)}/s</span> <span>↑ {fmt.bytes(lang, sys.net.send_rate)}/s</span>
          </dd>
        </div>
        <div>
          <dt>{t("netAll")}</dt>
          <dd>
            <span>↓ {fmt.bytes(lang, sys.net.received)}</span> <span>↑ {fmt.bytes(lang, sys.net.sent)}</span>
          </dd>
        </div>
        <div>
          <dt>{t("load")}</dt>
          <dd dir="ltr">{sys.load.map((l) => n(l, 2)).join(" · ")}</dd>
        </div>
        <div>
          <dt>{t("connections")}</dt>
          <dd>
            TCP {n(sys.tcp)} · UDP {n(sys.udp)}
          </dd>
        </div>
        <div>
          <dt>{t("machineUp")}</dt>
          <dd>{uptime(sys.uptime, lang, t)}</dd>
        </div>
        <div>
          <dt>{t("serverUp")}</dt>
          <dd>
            {uptime(sys.process.uptime, lang, t)} · {fmt.bytes(lang, sys.process.memory)}
          </dd>
        </div>
      </dl>
    </section>
  );
}

function Gauge(props: { label: string; value: number; text: string; sub: string }) {
  const level = props.value >= 90 ? "over" : props.value >= 70 ? "near" : "ok";
  return (
    <div className="gauge" data-level={level}>
      <div className="gauge-top">
        <span>{props.label}</span>
        <strong>{props.text}</strong>
      </div>
      <div className="gauge-bar" role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(props.value)} aria-label={props.label}>
        <span style={{ inlineSize: `${props.value}%` }} />
      </div>
      <span className="quiet small">
        <bdi dir="ltr">{props.sub}</bdi>
      </span>
    </div>
  );
}

function uptime(seconds: number, lang: "fa" | "en", t: ReturnType<typeof useLang>["t"]): string {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const n = (v: number) => fmt.number(lang, v);
  if (d > 0) return t("upDays", { d: n(d), h: n(h) });
  if (h > 0) return t("upHours", { h: n(h), m: n(m) });
  return t("upMinutes", { m: n(m) });
}
