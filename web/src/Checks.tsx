// SPDX-License-Identifier: AGPL-3.0-or-later
// A server's ways, tried from the panel as a client would, with what is
// wrong said in words and what to do; and the server's own users, made
// customers.

import { useState } from "react";
import { api, type AdoptView, type CheckView, type WayCheck } from "./api";
import * as fmt from "./format";
import { hasKey } from "./i18n";
import { ErrorLine, useErrorText, useLang } from "./ui";
import { label } from "./Ways";

export function CheckCard({ serverId }: { serverId: string }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [result, setResult] = useState<CheckView | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const run = async () => {
    setBusy(true);
    setError("");
    try {
      setResult(await api.checkWays(serverId));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const kind = (w: WayCheck) => (w.kind === "dns" ? "DNS" : w.kind === "cdn" ? "CDN" : label(w.kind));
  return (
    <section className="checks" aria-labelledby="checks-title">
      <div className="users-head">
        <h2 id="checks-title">{t("checkTitle")}</h2>
        <button onClick={run} disabled={busy}>
          {busy ? t("checking") : result ? t("checkAgain") : t("checkWays")}
        </button>
      </div>
      {!result && !busy && <p className="quiet small">{t("checkHelp")}</p>}
      {busy && <p className="quiet small">{t("checkingLong")}</p>}
      <ErrorLine text={error} />
      {result && (
        <>
          {result.local && <p className="note small">{t("checkLocal")}</p>}
          {result.ways.length === 0 && <p className="quiet">{t("checkNoWays")}</p>}
          <ul className="plain-list check-list">
            {result.ways.map((w) => (
              <li key={w.index} className="item check" data-ok={w.ok && w.out ? "yes" : "no"}>
                <div className="check-top">
                  <strong>{kind(w)}</strong>
                  <span className="check-state">
                    <span className="dot" aria-hidden="true" />
                    {w.ok && w.out ? t("checkWorks", { ms: fmt.number(lang, w.ms ?? 0) }) : t("checkFails")}
                  </span>
                </div>
                <p className="quiet small">
                  <bdi dir="ltr">{w.server}</bdi>
                </p>
                {!(w.ok && w.out) && <p className="check-why small">{why(t, w)}</p>}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

// why says in words what a problem is and what to do about it.
function why(t: ReturnType<typeof useLang>["t"], w: WayCheck): string {
  const vars = { port: w.port ?? "", proto: (w.proto ?? "tcp").toUpperCase(), server: w.server ?? "", detail: w.detail ?? "", error: w.error ?? "" };
  const code = "problem_" + (w.problem || w.reason || "other");
  return t(hasKey(code) ? code : "problem_other", vars);
}

export function AdoptBanner(props: { serverId: string; count: number; onDone: () => void }) {
  const { t, lang } = useLang();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<AdoptView | null>(null);
  if (props.count === 0 && !done) return null;
  const run = async () => {
    setBusy(true);
    setError("");
    try {
      const v = await api.adopt(props.serverId);
      setDone(v);
      props.onDone();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  if (done) {
    const skipped = Object.entries(done.skipped ?? {});
    return (
      <div className="note small" role="status">
        <p>{t("adopted", { n: fmt.number(lang, done.adopted.length) })}</p>
        {skipped.map(([name, why]) => (
          <p key={name}>
            <bdi dir="ltr">{name}</bdi>: <bdi dir="ltr">{why}</bdi>
          </p>
        ))}
      </div>
    );
  }
  return (
    <div className="note adopt">
      <p className="small">{t("notCustomers", { n: fmt.number(lang, props.count) })}</p>
      <ErrorLine text={error} />
      <button onClick={run} disabled={busy}>
        {t("adopt")}
      </button>
    </div>
  );
}
