// SPDX-License-Identifier: AGPL-3.0-or-later
// The panel's upkeep: its servers and itself brought up to date, one line
// each, and a backup of what it keeps.

import { useCallback, useEffect, useRef, useState } from "react";
import { api, type UpdateOf, type UpdatesView } from "./api";
import * as fmt from "./format";
import { Chevron, Confirm, ErrorLine, Sheet, Tag, useErrorText, useLang } from "./ui";

export function UpdatesGroup() {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [v, setV] = useState<UpdatesView | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [log, setLog] = useState<UpdateOf | null>(null);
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
  const newer = all.filter((u) => u.newer && u.can && !u.asked);
  return (
    <>
      <h2 className="group-heading">{t("updatesTitle")}</h2>
      {v && (
        <ul className="group">
          <UpdateRow u={v.panel} target="panel" busy={busy} onAsk={ask} onLog={setLog} />
          {v.servers.map((u) => (
            <UpdateRow key={u.id} u={u} target={u.id ?? ""} busy={busy} onAsk={ask} onLog={setLog} />
          ))}
          {newer.length > 1 && (
            <li>
              <button className="item" onClick={() => ask("all")} disabled={!!busy}>
                <span className="what">
                  <span className="title strong" style={{ color: "var(--on-tonal)" }}>
                    {t("updateAllN", { n: fmt.number(lang, newer.length) })}
                  </span>
                </span>
              </button>
            </li>
          )}
        </ul>
      )}
      <ErrorLine text={error} />
      <p className="help">{t("updatesHelpShort")}</p>
      {log && (
        <Sheet title={t("updateFailed")} onClose={() => setLog(null)}>
          <pre dir="ltr">{log.last?.log}</pre>
        </Sheet>
      )}
    </>
  );
}

function UpdateRow(props: { u: UpdateOf; target: string; busy: string; onAsk: (t: string) => void; onLog: (u: UpdateOf) => void }) {
  const { t } = useLang();
  const u = props.u;
  const failed = u.last && !u.last.ok && !u.asked;
  let end;
  if (u.error) end = <span className="value small bad-ink">{t("noAnswer")}</span>;
  else if (u.asked)
    end = (
      <span className="waiting small">
        <span className="dot" aria-hidden="true" />
        {t("updateAsked")}
      </span>
    );
  else if (u.newer && u.can)
    end = (
      <button onClick={() => props.onAsk(props.target)} disabled={!!props.busy}>
        {t("updateTo", { v: u.latest ?? "" })}
      </button>
    );
  else if (u.newer) end = null;
  else end = <Tag kind="ok">{t("upToDate")}</Tag>;
  return (
    <li className="item" style={{ paddingInlineEnd: 8 }}>
      <span className="what">
        <span className="title">
          <bdi>{u.name}</bdi>
        </span>
        <span className="sub ltr">
          {u.version || "?"}
        </span>
        {u.newer && !u.can && !u.asked && <span className="sub warn-ink">{t("updateCannotShort", { v: u.latest ?? "" })}</span>}
        {failed && (
          <button className="link-button small bad-ink" style={{ alignSelf: "flex-start" }} onClick={() => props.onLog(u)}>
            {t("updateFailedSee")}
          </button>
        )}
      </span>
      {end}
    </li>
  );
}

export function BackupGroup() {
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
    <>
      <h2 className="group-heading">{t("backupTitle")}</h2>
      <ul className="group">
        <li>
          <a className="item" href="api/backup" download>
            <span className="what">
              <span className="title">{t("backupDownload")}</span>
            </span>
            <Chevron />
          </a>
        </li>
        <li>
          <button className="item" onClick={() => file.current?.click()}>
            <span className="what">
              <span className="title">{t("backupRestore")}</span>
            </span>
            <Chevron />
          </button>
        </li>
      </ul>
      <input ref={file} type="file" accept="application/json,.json" hidden onChange={(e) => pick(e.target.files?.[0])} />
      <p className="help">{t("backupHelpShort")}</p>
      <ErrorLine text={error} />
      {done && (
        <p className="ok-line" role="status">
          {done}
        </p>
      )}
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
                setDone(t("backupRestored", { servers: fmt.number(lang, r.servers), customers: fmt.number(lang, r.customers) }));
              } catch (e) {
                setPending(null);
                setError(errorText(e));
              }
            }}
          />
        </Sheet>
      )}
    </>
  );
}
