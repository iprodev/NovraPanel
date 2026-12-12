// SPDX-License-Identifier: AGPL-3.0-or-later
// The panel's upkeep: its servers and itself brought up to date, and a
// backup of what it keeps.

import { useCallback, useEffect, useRef, useState } from "react";
import { api, type UpdateOf, type UpdatesView } from "./api";
import { Confirm, ErrorLine, Sheet, useErrorText, useLang } from "./ui";

export function UpdatesCard() {
  const { t } = useLang();
  const errorText = useErrorText();
  const [v, setV] = useState<UpdatesView | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const load = useCallback(async () => {
    try {
      setV(await api.updates());
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    load();
    // While anything is being updated, asked again often.
    const every = setInterval(() => document.visibilityState === "visible" && load(), 8000);
    return () => clearInterval(every);
  }, [load]);
  const ask = async (target: string) => {
    setBusy(target);
    setError("");
    try {
      setV(await api.askUpdate(target));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  };
  const all = v ? [v.panel, ...v.servers] : [];
  const anyNewer = all.some((u) => u.newer && u.can && !u.asked);
  return (
    <div className="setting">
      <div className="users-head">
        <h2>{t("updatesTitle")}</h2>
        {anyNewer && (
          <button className="primary" onClick={() => ask("all")} disabled={!!busy}>
            {t("updateAll")}
          </button>
        )}
      </div>
      <p className="quiet small">{t("updatesHelp")}</p>
      <ErrorLine text={error} />
      {v && (
        <ul className="plain-list update-list">
          <UpdateRow u={v.panel} target="panel" busy={busy} onAsk={ask} />
          {v.servers.map((u) => (
            <UpdateRow key={u.id} u={u} target={u.id ?? ""} busy={busy} onAsk={ask} />
          ))}
        </ul>
      )}
    </div>
  );
}

function UpdateRow(props: { u: UpdateOf; target: string; busy: string; onAsk: (t: string) => void }) {
  const { t } = useLang();
  const u = props.u;
  const failed = u.last && !u.last.ok && !u.asked;
  return (
    <li className="item update">
      <div className="update-top">
        <strong>{u.name}</strong>
        <span className="quiet small" dir="ltr">
          {u.version || "?"}
        </span>
      </div>
      {u.error ? (
        <p className="way-error small">
          <bdi dir="ltr">{u.error}</bdi>
        </p>
      ) : u.asked ? (
        <p className="waiting small" role="status">
          <span className="dot" aria-hidden="true" /> {t("updateAsked")}
        </p>
      ) : u.newer ? (
        <div className="row tight">
          <span className="small">{t("newerIs", { v: u.latest ?? "" })}</span>
          {u.can ? (
            <button onClick={() => props.onAsk(props.target)} disabled={!!props.busy}>
              {t("update")}
            </button>
          ) : (
            <span className="quiet small">{t("updateCannot")}</span>
          )}
        </div>
      ) : (
        <p className="ok-line small">{t("upToDate")}</p>
      )}
      {failed && (
        <details className="small">
          <summary className="way-error">{t("updateFailed")}</summary>
          <pre dir="ltr">{u.last?.log}</pre>
        </details>
      )}
    </li>
  );
}

export function BackupCard() {
  const { t, lang } = useLang();
  const errorText = useErrorText();
  const file = useRef<HTMLInputElement>(null);
  const [pending, setPending] = useState<unknown>(null);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");
  const pick = async (f: File | undefined) => {
    setError("");
    setDone("");
    if (!f) return;
    try {
      const v = JSON.parse(await f.text());
      if (v?.kind !== "novra-panel-backup") throw new Error();
      setPending(v);
    } catch {
      setError(t("backupBad"));
    }
    if (file.current) file.current.value = "";
  };
  return (
    <div className="setting">
      <h2>{t("backupTitle")}</h2>
      <p className="quiet small">{t("backupHelp")}</p>
      <ErrorLine text={error} />
      {done && (
        <p className="ok-line" role="status">
          {done}
        </p>
      )}
      <div className="row">
        <a className="button" href="api/backup" download>
          {t("backupDownload")}
        </a>
        <button onClick={() => file.current?.click()}>{t("backupRestore")}</button>
        <input ref={file} type="file" accept="application/json,.json" hidden onChange={(e) => pick(e.target.files?.[0])} />
      </div>
      {pending !== null && (
        <Sheet title={t("backupRestore")} onClose={() => setPending(null)}>
          <Confirm
            danger
            text={t("backupRestoreConfirm")}
            onNo={() => setPending(null)}
            onYes={async () => {
              try {
                const r = await api.restore(pending);
                setPending(null);
                setDone(t("backupRestored", { servers: r.servers.toLocaleString(lang === "fa" ? "fa-IR" : "en"), customers: r.customers.toLocaleString(lang === "fa" ? "fa-IR" : "en") }));
              } catch (e) {
                setPending(null);
                setError(errorText(e));
              }
            }}
          />
        </Sheet>
      )}
    </div>
  );
}
