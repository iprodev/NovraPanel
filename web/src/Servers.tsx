// SPDX-License-Identifier: AGPL-3.0-or-later
// The servers: whether each answers, and its figures.

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, type ServerView } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import { ErrorLine, Field, Sheet, useErrorText, useLang } from "./ui";

export function Servers() {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [list, setList] = useState<ServerView[] | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setBusy(true);
    try {
      setList(await api.servers());
      setError("");
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    load();
    const every = setInterval(() => document.visibilityState === "visible" && load(), 30000);
    return () => clearInterval(every);
  }, [load]);

  const totals = (list ?? []).reduce(
    (a, s) => (s.status ? { users: a.users + s.status.users, sessions: a.sessions + s.status.sessions, down: a.down + s.status.down, up: a.up + s.status.up } : a),
    { users: 0, sessions: 0, down: 0, up: 0 },
  );

  return (
    <section className="screen">
      <div className="screen-head">
        <h1>{t("servers")}</h1>
        <div className="row">
          <button onClick={load} disabled={busy} aria-label={t("refresh")} className="icon ghost">
            <svg viewBox="0 0 24 24" aria-hidden="true" className={busy ? "spin" : undefined}>
              <path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v4h-4" />
            </svg>
          </button>
          <button className="primary" onClick={() => setAdding(true)}>
            {t("addServer")}
          </button>
        </div>
      </div>
      <ErrorLine text={error} />
      {list === null && !error && <p className="quiet">{t("loading")}</p>}
      {list && list.length === 0 && <Empty onAdd={() => setAdding(true)} />}
      {list && list.length > 1 && (
        <dl className="figures compact">
          <Figure label={t("users")} value={fmt.number(lang, totals.users)} />
          <Figure label={t("connected")} value={fmt.number(lang, totals.sessions)} />
          <Figure label={t("down")} value={fmt.bytes(lang, totals.down)} />
          <Figure label={t("up")} value={fmt.bytes(lang, totals.up)} />
        </dl>
      )}
      {list && list.length > 0 && (
        <ul className="servers">
          {list.map((s) => (
            <li key={s.id}>
              <a href={href({ screen: "server", id: s.id })} className="server-row" data-ok={s.status ? "yes" : "no"}>
                <div className="server-name">
                  <strong>{s.name}</strong>
                  <span className="host" dir="ltr">
                    {s.host}
                  </span>
                </div>
                <div className="server-life">
                  <span className="dot" aria-hidden="true" />
                  {s.status ? t("answers") : t("noAnswer")}
                </div>
                {s.status ? (
                  <div className="server-figures">
                    <span>
                      <b>{fmt.number(lang, s.status.users)}</b> {t("users")}
                    </span>
                    <span>
                      <b>{fmt.number(lang, s.status.sessions)}</b> {t("connected")}
                    </span>
                    <span>
                      <b>{fmt.bytes(lang, s.status.down + s.status.up)}</b>
                    </span>
                  </div>
                ) : (
                  <p className="server-error">{s.error}</p>
                )}
              </a>
            </li>
          ))}
        </ul>
      )}
      {adding && (
        <AddServer
          onClose={() => setAdding(false)}
          onAdded={(s) => {
            setAdding(false);
            go({ screen: "server", id: s.id });
          }}
        />
      )}
    </section>
  );
}

export function Figure({ label, value }: { label: string; value: string }) {
  return (
    <div className="figure">
      <dt>{label}</dt>
      <dd>{value}</dd>
    </div>
  );
}

function Empty({ onAdd }: { onAdd: () => void }) {
  const { t } = useLang();
  return (
    <div className="empty">
      <h2>{t("noServers")}</h2>
      <p>{t("noServersHelp")}</p>
      <pre dir="ltr">
        <code>sudo novra-server panel -listen 8090{"\n"}sudo systemctl restart novra-server</code>
      </pre>
      <button className="primary" onClick={onAdd}>
        {t("addServer")}
      </button>
    </div>
  );
}

function AddServer(props: { onClose: () => void; onAdded: (s: ServerView) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [line, setLine] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      props.onAdded(await api.addServer(line.trim(), name.trim()));
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("addServer")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("line")} value={line} onChange={setLine} placeholder={t("linePlaceholder")} dir="ltr" multiline required />
        <Field label={`${t("serverName")} (${t("optional")})`} value={name} onChange={setName} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !line.trim()}>
            {busy ? t("adding") : t("add")}
          </button>
          <button type="button" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
