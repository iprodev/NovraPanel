// SPDX-License-Identifier: AGPL-3.0-or-later
// What a try of a way found, said in words with what to do; and a
// server's own users, made customers.

import { useState } from "react";
import { api, type AdoptView, type WayCheck } from "./api";
import * as fmt from "./format";
import { hasKey } from "./i18n";
import { ErrorLine, useErrorText, useLang } from "./ui";

// why says in words what a problem is and what to do about it.
export function why(t: ReturnType<typeof useLang>["t"], w: WayCheck): string {
  const vars = { port: w.port ?? "", proto: (w.proto ?? "tcp").toUpperCase(), server: w.server ?? "", detail: w.detail ?? "", error: w.error ?? "" };
  const code = "problem_" + (w.problem || w.reason || "other");
  return t(hasKey(code) ? code : "problem_other", vars);
}

// AdoptNote: the users of a server who are no customer, and the button
// that makes them customers.
export function AdoptNote(props: { serverId: string; names: string[]; onDone: () => void }) {
  const { t, lang } = useLang();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<AdoptView | null>(null);
  if (props.names.length === 0 && !done) return null;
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
      <div className="note" role="status">
        <p>{t("adopted", { n: fmt.number(lang, done.adopted.length) })}</p>
        {skipped.map(([name, why]) => (
          <p key={name} className="small">
            <bdi dir="ltr">{name}</bdi>: <bdi dir="ltr">{why}</bdi>
          </p>
        ))}
      </div>
    );
  }
  const shown = props.names.slice(0, 5);
  return (
    <div className="note warn">
      <p>
        {t("notCustomersNamed", { n: fmt.number(lang, props.names.length) })}{" "}
        {shown.map((n, i) => (
          <span key={n}>
            {i > 0 && t("comma")}
            <bdi dir="ltr" style={{ whiteSpace: "nowrap" }}>{n}</bdi>
          </span>
        ))}
        {props.names.length > shown.length && t("andMore", { n: fmt.number(lang, props.names.length - shown.length) })}. {t("adoptWhat")}
      </p>
      <ErrorLine text={error} />
      <button onClick={run} disabled={busy}>
        {t("adopt")}
      </button>
    </div>
  );
}
