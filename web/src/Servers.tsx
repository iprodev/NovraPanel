// SPDX-License-Identifier: AGPL-3.0-or-later
// The servers: whether each answers, how many customers each has and how
// many are on it now; the one line that adds another.

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, type Customer, type JoinView, type ServerView, type UpdatesView } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import { Chevron, ErrorLine, Field, Head, Icon, LinkBox, Sheet, useErrorText, useLang, useWide } from "./ui";

export function Servers() {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const wide = useWide("(min-width: 700px)");
  const [list, setList] = useState<ServerView[] | null>(null);
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [updates, setUpdates] = useState<UpdatesView | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);

  const load = useCallback(async () => {
    try {
      setList(await api.servers());
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
    api.customers().then(setCustomers, () => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    load();
    api.updates().then(setUpdates, () => {});
    const every = setInterval(() => document.visibilityState === "visible" && load(), 30000);
    return () => clearInterval(every);
  }, [load]);

  const up = (list ?? []).filter((s) => s.status).length;
  const newer = (updates?.servers ?? []).filter((u) => u.newer && u.can && !u.asked);
  // A customer's devices say the name of the server they are on.
  const onlineOn = (s: ServerView) => customers.reduce((n, c) => n + (c.online ?? []).filter((o) => o.server === s.name).length, 0);
  return (
    <section className="screen">
      <Head title={t("servers")}>
        <button className="primary" onClick={() => setAdding(true)}>
          <Icon name="plus" />
          {wide ? t("addServer") : t("add")}
        </button>
      </Head>
      <ErrorLine text={error} />
      {list === null && !error && <p className="quiet">{t("loading")}</p>}
      {list && list.length === 0 && (
        <div className="empty">
          <h2>{t("noServers")}</h2>
          <p>{t("noServersHelp")}</p>
          <button className="primary" onClick={() => setAdding(true)}>
            {t("addServer")}
          </button>
        </div>
      )}
      {list && list.length > 0 && (
        <>
          <p className="help" style={{ marginBlockStart: 0 }}>
            {up === list.length
              ? t("serversAllUp", { n: fmt.number(lang, list.length) })
              : t("serversSomeDown", { n: fmt.number(lang, list.length), up: fmt.number(lang, up), down: fmt.number(lang, list.length - up) })}
          </p>
          <ul className="group">
            {list.map((s) => {
              const count = customers.filter((c) => c.servers.includes(s.id)).length;
              const on = onlineOn(s);
              return (
                <li key={s.id}>
                  <a className="item" href={href({ screen: "server", id: s.id, tab: "status" })} style={{ minBlockSize: 72 }}>
                    <span className={s.status ? "dot" : "dot bad"} aria-hidden="true" />
                    <span className="what">
                      <span className="title strong">
                        <bdi>{s.name}</bdi>
                      </span>
                      <span className="sub ltr">
                        <bdi>{s.status?.address || s.host.replace(/:\d+$/, "")}</bdi>
                      </span>
                    </span>
                    {s.status ? (
                      <span className="end-col">
                        <span>{t("customersN", { n: fmt.number(lang, count) })}</span>
                        {on > 0 && <span className="live-ink" style={{ fontWeight: 700 }}>{t("onlineN", { n: fmt.number(lang, on) })}</span>}
                      </span>
                    ) : (
                      <span className="end-col">
                        <span className="bad-ink" style={{ fontWeight: 700 }}>
                          {t("noAnswer")}
                        </span>
                      </span>
                    )}
                    <Chevron />
                  </a>
                </li>
              );
            })}
          </ul>
          <ul className="group">
            <li>
              <a className="item" href={href({ screen: "reports" })}>
                <Icon name="chart" />
                <span className="what">
                  <span className="title">{t("reportsTitle")}</span>
                  <span className="sub">{t("reportsShort")}</span>
                </span>
                <Chevron />
              </a>
            </li>
          </ul>
          {newer.length > 0 && (
            <a className="note" href={href({ screen: "settings" })} style={{ flexDirection: "row", alignItems: "center" }}>
              <Icon name="up" />
              <span style={{ flex: 1, display: "flex", flexDirection: "column" }}>
                <strong>{t("updatesReady", { n: fmt.number(lang, newer.length) })}</strong>
                <span className="small ltr">
                  novra-server {newer[0].latest}
                </span>
              </span>
              <Chevron />
            </a>
          )}
          <p className="help">{t("serversHelp2")}</p>
        </>
      )}
      {adding && (
        <AddServer
          onClose={() => setAdding(false)}
          onAdded={(s) => {
            setAdding(false);
            go({ screen: "server", id: s.id, tab: "status" });
          }}
        />
      )}
    </section>
  );
}

function AddServer(props: { onClose: () => void; onAdded: (s: ServerView) => void }) {
  const { t } = useLang();
  const [byLine, setByLine] = useState(false);
  return (
    <Sheet title={t("addServer")} onClose={props.onClose} wide>
      <div className="segments" role="tablist">
        <button role="tab" aria-selected={!byLine} onClick={() => setByLine(false)}>
          {t("joinTab")}
        </button>
        <button role="tab" aria-selected={byLine} onClick={() => setByLine(true)}>
          {t("lineTab")}
        </button>
      </div>
      {byLine ? <AddByLine {...props} /> : <Join {...props} />}
    </Sheet>
  );
}

// Join shows the one line to run on the new server, and waits for it to
// come.
function Join(props: { onClose: () => void; onAdded: (s: ServerView) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [join, setJoin] = useState<JoinView | null>(null);
  const [error, setError] = useState("");
  const [lastTry, setLastTry] = useState("");
  const make = useCallback(async () => {
    setError("");
    setLastTry("");
    try {
      setJoin(await api.newJoin());
    } catch (e) {
      setError(errorText(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    make();
  }, [make]);
  useEffect(() => {
    if (!join) return;
    const every = setInterval(async () => {
      try {
        const now = await api.join(join.token);
        if (now.server) {
          clearInterval(every);
          props.onAdded(await api.server(now.server));
        } else if (now.error) {
          setLastTry(now.error);
        }
      } catch {
        // asked again in a moment
      }
    }, 3000);
    return () => clearInterval(every);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [join]);
  if (error) return <ErrorLine text={error} />;
  if (!join) return <p className="quiet">{t("loading")}</p>;
  const address = location.origin + join.path + (join.pin ? "#pin=" + join.pin : "");
  const command = `curl -fsSL https://github.com/iprodev/NovraServer/releases/latest/download/install.sh | sudo sh -s -- -join '${address}'`;
  return (
    <div className="form">
      <p>{t("joinHelp")}</p>
      <LinkBox link={command} />
      <p className="quiet small">{t("joinNote")}</p>
      {notReachable() && <p className="note small">{t("joinNotHere")}</p>}
      {lastTry ? (
        <p className="way-error small" role="status">
          {t("joinFailed")} <bdi dir="ltr">{lastTry}</bdi>
        </p>
      ) : (
        <p className="waiting small" role="status">
          <span className="dot" aria-hidden="true" /> {t("joinWaiting")}
        </p>
      )}
      <div className="row">
        <button type="button" onClick={make}>
          {t("joinAgain")}
        </button>
        <button type="button" className="ghost" onClick={props.onClose}>
          {t("close")}
        </button>
      </div>
    </div>
  );
}

// notReachable: this page is open where another machine cannot reach it
// (on this machine itself), or without TLS, which the line needs.
function notReachable() {
  const h = location.hostname;
  return location.protocol !== "https:" || h === "localhost" || h === "::1" || h === "[::1]" || h.startsWith("127.");
}

function AddByLine(props: { onClose: () => void; onAdded: (s: ServerView) => void }) {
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
    <form onSubmit={submit} className="form">
      <p className="quiet small">{t("lineHelp")}</p>
      <pre dir="ltr" className="small">
        <code>sudo novra-server panel -listen 8090{"\n"}sudo systemctl restart novra-server</code>
      </pre>
      <Field label={t("line")} value={line} onChange={setLine} placeholder={t("linePlaceholder")} dir="ltr" multiline required />
      <Field label={`${t("serverName")} (${t("optional")})`} value={name} onChange={setName} />
      <ErrorLine text={error} />
      <div className="row">
        <button className="primary" type="submit" disabled={busy || !line.trim()}>
          {busy ? t("adding") : t("add")}
        </button>
        <button type="button" className="ghost" onClick={props.onClose}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
