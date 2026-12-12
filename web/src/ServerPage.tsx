// SPDX-License-Identifier: AGPL-3.0-or-later
// One server, in three parts: how it stands (the machine, its customers,
// its version), its ways in, and its routing.

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, checkUser, type CheckView, type Customer, type ServerView, type UpdateOf, type UsageView, type User } from "./api";
import { go, href, type Tab } from "./App";
import * as fmt from "./format";
import { AdoptNote } from "./Checks";
import { OnlineList } from "./Customers";
import { MachineCard } from "./System";
import { WaysTab } from "./Ways";
import { RoutingTab } from "./Routing";
import { Actions, Chevron, Confirm, ErrorLine, Field, Head, Icon, MoreIcon, Sheet, Tag, UsageChart, useErrorText, useLang } from "./ui";

export function ServerPage({ id, tab }: { id: string; tab: Tab }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [server, setServer] = useState<ServerView | null>(null);
  const [users, setUsers] = useState<User[] | null>(null);
  const [customers, setCustomers] = useState<Customer[] | null>(null);
  const [update, setUpdate] = useState<UpdateOf | null>(null);
  const [checks, setChecks] = useState<CheckView | null>(null);
  const [error, setError] = useState("");
  const [asking, setAsking] = useState<"" | "more" | "rename" | "line" | "remove">("");

  const load = useCallback(async () => {
    try {
      const s = await api.server(id);
      setServer(s);
      setError("");
      if (s.status) {
        // The panel's own user, for trying the ways, is no one's.
        api.users(id).then((u) => setUsers(u.filter((x) => x.name !== checkUser)), () => {});
      }
    } catch (e) {
      setError(errorText(e));
    }
    api.customers().then(setCustomers, () => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const loadUpdate = useCallback(() => {
    api.updates().then((v) => setUpdate(v.servers.find((u) => u.id === id) ?? null), () => {});
  }, [id]);

  useEffect(() => {
    setServer(null);
    setUsers(null);
    setChecks(null);
    load();
    loadUpdate();
    const every = setInterval(() => document.visibilityState === "visible" && load(), 20000);
    return () => clearInterval(every);
  }, [load, loadUpdate]);

  const st = server?.status;
  const tabs: [Tab, string][] = [
    ["status", t("statusTab")],
    ["ways", t("ways")],
    ["routing", t("routing")],
  ];
  return (
    <section className="screen">
      <Head title={server?.name ?? "…"} back={href({ screen: "servers" })}>
        <button className="icon" aria-label={t("serverActions")} onClick={() => setAsking("more")} disabled={!server}>
          <MoreIcon />
        </button>
      </Head>
      {server && (
        <div className="under-head">
          <bdi dir="ltr">{st?.address || server.host.replace(/:\d+$/, "")}</bdi>
          {st ? <Tag kind="ok">{t("answers")}</Tag> : <Tag kind="bad">{t("noAnswer")}</Tag>}
        </div>
      )}
      <ErrorLine text={error} />
      {server?.error && (
        <div className="note bad">
          <strong>{t("serverDown")}</strong>
          <span dir="auto" className="small">
            {server.error}
          </span>
          <span className="small">{t("serverDownHelp")}</span>
        </div>
      )}

      <div className="segments" role="tablist" aria-label={t("serverParts")}>
        {tabs.map(([k, word]) => (
          <a key={k} role="tab" aria-selected={tab === k} href={href({ screen: "server", id, tab: k })}>
            {word}
          </a>
        ))}
      </div>

      {server && tab === "status" && <StatusTab server={server} users={users} customers={customers} update={update} onUpdate={loadUpdate} onChanged={load} />}
      {server && st && tab === "ways" && <WaysTab serverId={id} address={st.address} checks={checks} onChecks={setChecks} onChanged={load} />}
      {server && st && tab === "routing" && <RoutingTab serverId={id} />}

      {asking === "more" && server && (
        <Actions
          title={server.name}
          onClose={() => setAsking("")}
          items={[
            { label: t("rename"), onClick: () => setAsking("rename") },
            { label: t("newLine"), sub: t("newLineHelp"), onClick: () => setAsking("line") },
            { label: t("removeServer"), danger: true, onClick: () => setAsking("remove") },
          ]}
        />
      )}
      {asking === "rename" && server && (
        <ServerField
          title={t("rename")}
          label={t("serverName")}
          start={server.name}
          onClose={() => setAsking("")}
          onSave={async (v) => {
            setServer(await api.renameServer(id, v.trim()));
            setAsking("");
          }}
        />
      )}
      {asking === "line" && server && (
        <ServerField
          title={t("newLine")}
          label={t("line")}
          hint={t("newLineHelp")}
          start=""
          multiline
          dir="ltr"
          placeholder={t("linePlaceholder")}
          onClose={() => setAsking("")}
          onSave={async (v) => {
            setServer(await api.newLine(id, v.trim()));
            setAsking("");
            load();
          }}
        />
      )}
      {asking === "remove" && server && (
        <Sheet title={t("removeServer")} onClose={() => setAsking("")}>
          <Confirm
            danger
            yes={t("remove")}
            text={t("removeServerConfirm", { name: server.name })}
            onNo={() => setAsking("")}
            onYes={async () => {
              await api.removeServer(id);
              go({ screen: "servers" }, true);
            }}
          />
        </Sheet>
      )}
    </section>
  );
}

function StatusTab(props: { server: ServerView; users: User[] | null; customers: Customer[] | null; update: UpdateOf | null; onUpdate: () => void; onChanged: () => void }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [online, setOnline] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [usage, setUsage] = useState<UsageView | null>(null);
  const s = props.server;
  useEffect(() => {
    api.serverUsage(s.id).then(setUsage, () => setUsage(null));
  }, [s.id]);
  const st = s.status;
  const mine = (props.customers ?? []).filter((c) => c.servers.includes(s.id));
  const devices = (props.users ?? []).flatMap((u) => (u.online ?? []).map((o) => ({ ...o, who: u.name })));
  const strangers = (props.users ?? []).filter((u) => u.name !== "keyless" && !mine.some((c) => c.name === u.name));
  const u = props.update;
  const ask = async () => {
    setBusy(true);
    setError("");
    try {
      await api.askUpdate(s.id);
      props.onUpdate();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {st && <MachineCard serverId={s.id} />}
      <ul className="group">
        <li>
          <a className="item" href={href({ screen: "customers", server: s.id })}>
            <span className="what">
              <span className="title">{t("customersHere")}</span>
            </span>
            <span className="value">{props.customers ? fmt.number(lang, mine.length) : "…"}</span>
            <Chevron />
          </a>
        </li>
        {st && (
          <li>
            <button className="item" onClick={() => setOnline(true)} disabled={!props.users}>
              <span className="what">
                <span className="title">{t("devicesOnline")}</span>
              </span>
              <span className={devices.length > 0 ? "value live-ink" : "value"} style={devices.length > 0 ? { fontWeight: 700 } : undefined}>
                {fmt.number(lang, devices.length)}
              </span>
              <Chevron />
            </button>
          </li>
        )}
        {st && (
          <li className="item">
            <span className="what">
              <span className="title">{t("traffic")}</span>
            </span>
            <span className="value">{t("trafficBoth", { down: fmt.bytes(lang, st.down), up: fmt.bytes(lang, st.up) })}</span>
          </li>
        )}
        {st && (
          <li className="item" style={{ paddingInlineEnd: 8 }}>
            <span className="what">
              <span className="title">{t("version")}</span>
              <span className="sub ltr">
                novra-server {st.version || "?"}
              </span>
              {u?.newer && !u.can && !u.asked && <span className="sub warn-ink">{t("updateCannotShort", { v: u.latest ?? "" })}</span>}
            </span>
            {u?.asked ? (
              <span className="waiting small">
                <span className="dot" aria-hidden="true" />
                {t("updateAsked")}
              </span>
            ) : u?.newer && u.can ? (
              <button onClick={ask} disabled={busy}>
                {t("updateTo", { v: u.latest ?? "" })}
              </button>
            ) : u?.newer ? null : u ? (
              <Tag kind="ok">{t("upToDate")}</Tag>
            ) : null}
          </li>
        )}
      </ul>
      <h2 className="group-heading">{t("usageDays")}</h2>
      <div className="group chart-card">{usage ? <UsageChart days={usage.days} label={t("usageDays")} /> : <p className="quiet small chart-empty">{t("loading")}</p>}</div>
      <ul className="group">
        <li>
          <a className="item" href={href({ screen: "reports", server: s.id })}>
            <Icon name="chart" />
            <span className="what">
              <span className="title">{t("reportsTitle")}</span>
              <span className="sub">{t("reportsShort")}</span>
            </span>
            <Chevron />
          </a>
        </li>
      </ul>
      {u?.last && !u.last.ok && !u.asked && (
        <details className="note bad small">
          <summary>{t("updateFailed")}</summary>
          <pre dir="ltr">{u.last.log}</pre>
        </details>
      )}
      <ErrorLine text={error} />
      {props.users && props.customers && <AdoptNote serverId={s.id} names={strangers.map((x) => x.name)} onDone={props.onChanged} />}
      {online && (
        <Sheet title={t("devicesOnline")} onClose={() => setOnline(false)}>
          <OnlineList online={devices} who />
        </Sheet>
      )}
    </>
  );
}

function ServerField(props: {
  title: string;
  label: string;
  hint?: string;
  start: string;
  multiline?: boolean;
  dir?: "ltr" | "auto";
  placeholder?: string;
  onClose: () => void;
  onSave: (v: string) => Promise<void>;
}) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [v, setV] = useState(props.start);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await props.onSave(v);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={props.title} onClose={props.onClose}>
      <form className="form" onSubmit={submit}>
        <Field label={props.label} hint={props.hint} value={v} onChange={setV} dir={props.dir} multiline={props.multiline} placeholder={props.placeholder} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !v.trim() || v === props.start}>
            {busy ? t("saving") : t("save")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
