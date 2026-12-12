// SPDX-License-Identifier: AGPL-3.0-or-later
// Which ways work where: each time the Novra app connects, it tells the
// server how the server's ways did, with the mobile network it is on; the
// server keeps the country it came from, not its address. Here they are by
// country, mobile network and way, the ways that work best first.

import { useEffect, useMemo, useState } from "react";
import { api, type ReportGroup, type ReportTry, type ReportsView } from "./api";
import { href } from "./App";
import * as fmt from "./format";
import type { Key, Lang } from "./i18n";
import { Bar, ErrorLine, Head, useErrorText, useLang } from "./ui";

type T = (key: Key, vars?: Record<string, string | number>) => string;

// flag is a country's flag, from its two letters.
export function flag(code?: string): string {
  if (!code || code.length !== 2) return "";
  return String.fromCodePoint(...[...code.toUpperCase()].map((c) => 0x1f1a5 + c.charCodeAt(0)));
}

// countryName is a country's name in the page's language.
export function countryName(lang: Lang, code: string | undefined, t: T): string {
  if (!code) return t("unknownCountry");
  try {
    return new Intl.DisplayNames([lang], { type: "region" }).of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}

// WayName says a way as the server's ways are named: "TLS:443 · whole".
export function WayName({ w }: { w: { way: string; form?: string; port?: number } }) {
  const { t } = useLang();
  return (
    <>
      <bdi dir="ltr">
        {w.way.toUpperCase()}
        {w.port ? `:${w.port}` : ""}
      </bdi>
      {w.form ? ` · ${t(("form_" + w.form) as Key) || w.form}` : ""}
    </>
  );
}

// operatorFa are the names of Iran's mobile networks as people there say
// them.
const operatorFa: Record<string, string> = {
  "432-11": "همراه اول",
  "432-35": "ایرانسل",
  "432-20": "رایتل",
  "432-32": "تالیا",
  "432-70": "مخابرات",
  "432-93": "ایرافون",
};

export function operatorName(lang: Lang, code?: string, name?: string): string | undefined {
  if (lang === "fa" && code && operatorFa[code]) return operatorFa[code];
  return name;
}

export function whyWord(why: string | undefined, t: T): string {
  const k = ("why_" + (why || "other")) as Key;
  return t(k);
}

export function Reports({ server }: { server?: string }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [days, setDays] = useState(7);
  const [country, setCountry] = useState("");
  const [view, setView] = useState<ReportsView | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    api.reports(days, server ?? "", country).then(
      (v) => {
        if (!live) return;
        setView(v);
        setError("");
      },
      (e) => live && setError(errorText(e)),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [days, server, country]);

  // The groups, by country and network.
  const sections = useMemo(() => {
    const out: { key: string; country?: string; operator?: string; name?: string; groups: ReportGroup[] }[] = [];
    for (const g of view?.groups ?? []) {
      const key = `${g.country ?? ""}|${g.operator ?? ""}`;
      let s = out.find((x) => x.key === key);
      if (!s) {
        s = { key, country: g.country, operator: g.operator, name: g.operator_name, groups: [] };
        out.push(s);
      }
      s.groups.push(g);
    }
    return out;
  }, [view]);

  const onServer = server ? view?.servers.find((s) => s.id === server) : undefined;
  const old = (view?.servers ?? []).filter((s) => !s.keeps);
  return (
    <section className="screen">
      <Head title={t("reportsTitle")} back={server ? href({ screen: "server", id: server, tab: "status" }) : href({ screen: "servers" })} />
      <p className="help" style={{ marginBlockStart: 0 }}>
        {t("reportsHelp")}
      </p>
      <div className="segments" role="group" aria-label={t("period")}>
        {[1, 7, 30].map((d) => (
          <button key={d} aria-pressed={days === d} onClick={() => setDays(d)}>
            {d === 1 ? t("lastDay") : t("lastNDays", { n: fmt.number(lang, d) })}
          </button>
        ))}
      </div>
      {(view?.servers.length ?? 0) > 1 && (
        <div className="chips" role="group" aria-label={t("servers")}>
          <a className="button" href={href({ screen: "reports" })} aria-pressed={!server}>
            {t("allServers")}
          </a>
          {view!.servers.map((s) => (
            <a key={s.id} className="button" href={href({ screen: "reports", server: s.id })} aria-pressed={server === s.id}>
              <bdi>{s.name}</bdi> {fmt.number(lang, s.reports)}
            </a>
          ))}
        </div>
      )}
      {(view?.countries.length ?? 0) > 1 && (
        <div className="chips" role="group" aria-label={t("countries")}>
          <button aria-pressed={country === ""} onClick={() => setCountry("")}>
            {t("allCountries")}
          </button>
          {view!.countries.filter((c) => c.country).map((c) => (
            <button key={c.country || "-"} aria-pressed={country === c.country} onClick={() => setCountry(c.country)}>
              {flag(c.country)} {countryName(lang, c.country, t)} {fmt.number(lang, c.reports)}
            </button>
          ))}
        </div>
      )}
      <ErrorLine text={error} />
      {view === null && !error && <p className="quiet">{t("loading")}</p>}
      {view && view.total === 0 && (
        <div className="empty">
          <h2>{onServer ? t("noReportsOn", { name: onServer.name }) : t("noReports")}</h2>
          <p>{t("noReportsHelp")}</p>
        </div>
      )}
      {sections.map((s) => (
        <div key={s.key}>
          <h2 className="group-heading">
            {flag(s.country)} {countryName(lang, s.country, t)}
            {t("comma")}
            {s.operator ? (
              <>
                {operatorName(lang, s.operator, s.name) || t("mobileNetwork")} <bdi dir="ltr" className="quiet">{s.operator}</bdi>
              </>
            ) : (
              t("otherNetworks")
            )}
          </h2>
          <ul className="group">
            {s.groups.map((g) => (
              <WayRow key={`${g.way}|${g.form}|${g.port}`} g={g} />
            ))}
          </ul>
        </div>
      ))}
      {old.length > 0 && (
        <div className="note">
          <strong>{t("serversWithoutReports")}</strong>
          <span className="small">
            {old.map((s, i) => (
              <span key={s.id}>
                {i > 0 && t("comma")}
                <bdi>{s.name}</bdi>
              </span>
            ))}
          </span>
          <span className="small">{t("serversWithoutReportsHelp")}</span>
        </div>
      )}
      {view?.asked && <p className="help">{t("reportsAsked", { time: fmt.time(lang, new Date(view.asked)) })}</p>}
    </section>
  );
}

function WayRow({ g }: { g: ReportGroup }) {
  const { lang, t } = useLang();
  const all = g.ok + g.failed;
  const share = all > 0 ? g.ok / all : 0;
  const why = Object.entries(g.why ?? {}).sort((a, b) => b[1] - a[1]);
  return (
    <li className="item stack">
      <div style={{ display: "flex", alignItems: "baseline", gap: 10, justifyContent: "space-between" }}>
        <span className="title" style={{ fontWeight: 700 }}>
          <WayName w={g} />
        </span>
        <span className={share >= 0.7 ? "live-ink small" : share >= 0.3 ? "warn-ink small" : "bad-ink small"} style={{ fontWeight: 700 }}>
          {t("percentN", { n: fmt.number(lang, Math.round(share * 100)) })}
        </span>
      </div>
      <Bar share={share} level={share >= 0.7 ? undefined : share >= 0.3 ? "warn" : "bad"} />
      <span className="sub">
        {t("okOfAll", { ok: fmt.number(lang, g.ok), all: fmt.number(lang, all) })}
        {g.ms ? (
          <>
            {t("comma")}
            {t("msN", { n: fmt.number(lang, g.ms) })}
          </>
        ) : null}
        {why.length > 0 && (
          <>
            {t("comma")}
            {why.map(([w, n], i) => (
              <span key={w}>
                {i > 0 && t("comma")}
                {whyWord(w, t)} {fmt.number(lang, n)}
              </span>
            ))}
          </>
        )}
      </span>
    </li>
  );
}

// TriesLine says what one connection tried: each way, connected or why
// not.
export function TriesLine({ tries }: { tries: ReportTry[] }) {
  const { lang, t } = useLang();
  return (
    <span className="tries">
      {tries.map((tr, i) => (
        <span key={i} className={tr.ok ? "tag ok" : "tag bad"}>
          <WayName w={tr} /> {tr.ok ? t("msN", { n: fmt.number(lang, tr.ms ?? 0) }) : whyWord(tr.why, t)}
        </span>
      ))}
    </span>
  );
}
