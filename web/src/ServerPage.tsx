// SPDX-License-Identifier: AGPL-3.0-or-later
// One server: its figures and its users, who are added, changed and
// removed here.

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { api, checkUser, type Customer, type ServerView, type User } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import { Figure } from "./Servers";
import { Confirm, Ends, ErrorLine, Field, LinkBox, Meter, Qr, Sheet, StateWord, useErrorText, useLang } from "./ui";
import { UserSheet } from "./UserSheet";
import { RoutingSheet } from "./Routing";
import { WaysSection } from "./Ways";
import { SystemCard } from "./System";
import { WaysOf } from "./Customers";
import { AdoptBanner, CheckCard } from "./Checks";

export function ServerPage({ id, user }: { id: string; user?: string }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [server, setServer] = useState<ServerView | null>(null);
  const [users, setUsers] = useState<User[] | null>(null);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const [added, setAdded] = useState<User | null>(null);
  const [managing, setManaging] = useState(false);
  const [routing, setRouting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [updated, setUpdated] = useState<Date | null>(null);
  const [customers, setCustomers] = useState<Customer[] | null>(null);

  const load = useCallback(async () => {
    setBusy(true);
    try {
      const [s, u] = await Promise.all([api.server(id), api.users(id).catch((e) => Promise.reject(e))]);
      setServer(s);
      // The panel's own user, for trying the ways, is no one's.
      setUsers(u.filter((x) => x.name !== checkUser));
      api.customers().then(setCustomers, () => {});
      setError("");
      setUpdated(new Date());
    } catch (e) {
      setError(errorText(e));
      api.server(id).then(setServer, () => {});
    } finally {
      setBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  useEffect(() => {
    setServer(null);
    setUsers(null);
    load();
    const every = setInterval(() => document.visibilityState === "visible" && load(), 20000);
    return () => clearInterval(every);
  }, [load]);

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = (users ?? []).filter((u) => !q || u.name.toLowerCase().includes(q) || (u.note ?? "").toLowerCase().includes(q));
    return list.sort((a, b) => a.name.localeCompare(b.name));
  }, [users, query]);

  const open = users?.find((u) => u.name === user);
  const replace = (u: User) => setUsers((list) => (list ?? []).map((o) => (o.name === u.name ? { ...o, ...u } : o)));
  const st = server?.status;

  return (
    <section className="screen">
      <a className="back" href={href({ screen: "servers" })}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M15 6l-6 6 6 6" />
        </svg>
        {t("servers")}
      </a>
      <div className="screen-head">
        <div>
          <h1>{server?.name ?? "…"}</h1>
          {server && (
            <p className="quiet host" dir="ltr">
              {server.host}
            </p>
          )}
        </div>
        <div className="row">
          <button onClick={load} disabled={busy} aria-label={t("refresh")} className="icon ghost">
            <svg viewBox="0 0 24 24" aria-hidden="true" className={busy ? "spin" : undefined}>
              <path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v4h-4" />
            </svg>
          </button>
          <button className="ghost" onClick={() => setRouting(true)} disabled={!server || !!server.error}>
            {t("routing")}
          </button>
          <button className="icon ghost" onClick={() => setManaging(true)} aria-label={t("settings")}>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="5" cy="12" r="1.4" />
              <circle cx="12" cy="12" r="1.4" />
              <circle cx="19" cy="12" r="1.4" />
            </svg>
          </button>
        </div>
      </div>
      <ErrorLine text={error || server?.error || ""} />
      {st && (
        <>
          <dl className="figures">
            <Figure label={t("users")} value={fmt.number(lang, st.users)} />
            <Figure label={t("connected")} value={fmt.number(lang, st.sessions)} />
            <Figure label={t("down")} value={fmt.bytes(lang, st.down)} />
            <Figure label={t("up")} value={fmt.bytes(lang, st.up)} />
          </dl>
          <p className="quiet small">
            {st.version && <span dir="ltr">{t("serverVersion", { v: st.version })}</span>}
            {st.since && <span>{t("since", { date: fmt.date(lang, st.since) })}</span>}
            {updated && <span>{t("lastUpdated", { time: fmt.time(lang, updated) })}</span>}
          </p>
        </>
      )}

      {server && !server.error && <SystemCard serverId={id} />}

      {server && !server.error && <WaysSection serverId={id} address={st?.address} onChanged={load} />}

      {server && !server.error && <CheckCard serverId={id} />}

      {users && customers && (
        <AdoptBanner
          serverId={id}
          count={users.filter((u) => u.name !== "keyless" && !customers.some((c) => c.name === u.name && c.servers.includes(id))).length}
          onDone={load}
        />
      )}

      {users && (
        <>
          <div className="users-head">
            <h2>{t("users")}</h2>
            <button className="primary" onClick={() => setAdding(true)}>
              {t("addUser")}
            </button>
          </div>
          {users.length > 6 && (
            <input className="search" type="search" placeholder={t("search")} aria-label={t("search")} value={query} onChange={(e) => setQuery(e.target.value)} />
          )}
          {users.length === 0 && <p className="quiet">{t("noUsers")}</p>}
          {users.length > 0 && shown.length === 0 && <p className="quiet">{t("noMatch")}</p>}
          <ul className="users">
            {shown.map((u) => (
              <li key={u.name}>
                <a className="user-row" href={href({ screen: "server", id, user: u.name })} data-state={u.state}>
                  <div className="user-top">
                    <strong dir="ltr">{u.name}</strong>
                    <StateWord state={u.state} />
                  </div>
                  <Meter used={u.used} quota={u.quota} state={u.state} />
                  <div className="user-bottom">
                    <span>
                      {u.quota > 0
                        ? t("usedOf", { used: fmt.bytes(lang, u.used), quota: fmt.bytes(lang, u.quota) })
                        : t("usedNoLimit", { used: fmt.bytes(lang, u.used) })}
                    </span>
                    <span>
                      <Ends at={u.expires_at} state={u.state} />
                    </span>
                  </div>
                  {(u.note || (u.online?.length ?? u.sessions) > 0 || u.devices) && (
                    <div className="user-note">
                      {(u.online?.length ?? 0) > 0 ? (
                        <span className="live">
                          {u.devices ? t("devicesOf", { n: fmt.number(lang, u.online!.length), of: fmt.number(lang, u.devices) }) : t("devicesOn", { n: fmt.number(lang, u.online!.length) })} · <WaysOf online={u.online!} />
                        </span>
                      ) : u.online === undefined && u.sessions > 0 ? (
                        <span className="live">{t("sessions", { n: fmt.number(lang, u.sessions) })}</span>
                      ) : u.devices ? (
                        <span>{t("devicesOf", { n: fmt.number(lang, 0), of: fmt.number(lang, u.devices) })}</span>
                      ) : null}
                      {u.note && <span>{u.note}</span>}
                    </div>
                  )}
                </a>
              </li>
            ))}
          </ul>
        </>
      )}

      {adding && (
        <AddUser
          id={id}
          onClose={() => setAdding(false)}
          onAdded={(u) => {
            setAdding(false);
            setUsers((list) => [...(list ?? []), u]);
            setAdded(u);
          }}
        />
      )}
      {added && (
        <Sheet title={added.name} onClose={() => setAdded(null)}>
          <p>{added.link ? t("added", { name: added.name }) : t("noLinkYet", { name: added.name })}</p>
          {added.link && (
            <>
              <Qr text={added.link} />
              <LinkBox link={added.link} />
            </>
          )}
        </Sheet>
      )}
      {open && (
        <UserSheet
          serverId={id}
          user={open}
          onClose={() => go({ screen: "server", id })}
          onChanged={replace}
          onRemoved={(name) => {
            setUsers((list) => (list ?? []).filter((o) => o.name !== name));
            go({ screen: "server", id }, true);
          }}
        />
      )}
      {routing && server && <RoutingSheet serverId={id} serverName={server.name} onClose={() => setRouting(false)} />}
      {managing && server && (
        <ManageServer
          server={server}
          onClose={() => setManaging(false)}
          onChanged={(s) => {
            setServer(s);
            setManaging(false);
            load();
          }}
          onRemoved={() => go({ screen: "servers" }, true)}
        />
      )}
    </section>
  );
}

function AddUser(props: { id: string; onClose: () => void; onAdded: (u: User) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [quota, setQuota] = useState("50");
  const [days, setDays] = useState("30");
  const [devices, setDevices] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const d = parseInt(fmt.digitsInput(days), 10);
    const n = parseInt(fmt.digitsInput(devices), 10);
    try {
      props.onAdded(
        await api.addUser(props.id, {
          name: name.trim(),
          quota: fmt.quotaInput(quota) || undefined,
          days: Number.isFinite(d) && d > 0 ? d : undefined,
          devices: Number.isFinite(n) && n > 0 ? n : undefined,
          note: note.trim() || undefined,
        }),
      );
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("addUser")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("name")} hint={t("userNameHelp")} value={name} onChange={setName} dir="ltr" required />
        <div className="pair">
          <Field label={t("quota")} hint={t("quotaHelp")} value={quota} onChange={setQuota} dir="ltr" placeholder={t("quotaPlaceholder")} />
          <Field label={t("days")} hint={t("daysHelp")} value={days} onChange={setDays} dir="ltr" inputMode="numeric" placeholder={t("daysPlaceholder")} />
        </div>
        <Field label={`${t("devices")} (${t("optional")})`} hint={t("devicesHelp")} value={devices} onChange={setDevices} dir="ltr" inputMode="numeric" />
        <Field label={`${t("note")} (${t("optional")})`} value={note} onChange={setNote} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !name.trim()}>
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

function ManageServer(props: { server: ServerView; onClose: () => void; onChanged: (s: ServerView) => void; onRemoved: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [name, setName] = useState(props.server.name);
  const [line, setLine] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState(false);
  const run = async (fn: () => Promise<ServerView>) => {
    setBusy(true);
    setError("");
    try {
      props.onChanged(await fn());
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <Sheet title={props.server.name} onClose={props.onClose}>
      <form
        className="form"
        onSubmit={(e) => {
          e.preventDefault();
          run(() => api.renameServer(props.server.id, name));
        }}
      >
        <Field label={t("rename")} value={name} onChange={setName} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !name.trim() || name === props.server.name}>
            {t("save")}
          </button>
        </div>
      </form>
      <form
        className="form"
        onSubmit={(e) => {
          e.preventDefault();
          run(() => api.newLine(props.server.id, line.trim()));
        }}
      >
        <Field label={t("newLine")} hint={t("newLineHelp")} value={line} onChange={setLine} dir="ltr" placeholder={t("linePlaceholder")} multiline />
        <div className="row">
          <button type="submit" disabled={busy || !line.trim()}>
            {t("save")}
          </button>
        </div>
      </form>
      <ErrorLine text={error} />
      <div className="danger-zone">
        {removing ? (
          <Confirm
            danger
            text={t("removeServerConfirm", { name: props.server.name })}
            onNo={() => setRemoving(false)}
            onYes={async () => {
              await api.removeServer(props.server.id);
              props.onRemoved();
            }}
          />
        ) : (
          <button className="danger" onClick={() => setRemoving(true)}>
            {t("removeServer")}
          </button>
        )}
      </div>
    </Sheet>
  );
}
