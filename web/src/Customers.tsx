// SPDX-License-Identifier: AGPL-3.0-or-later
// Customers: one person on as many servers as they are given, with one
// link that reaches them all, one quota, one end and one number of
// devices; what they use on every server counted together. Each has a
// page of their own, which is also their subscription.

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { api, type Customer, type CustomerChange, type Online, type ServerView } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import { Confirm, Ends, ErrorLine, Field, LinkBox, Meter, Qr, Sheet, StateWord, useErrorText, useLang } from "./ui";
import { OneField } from "./UserSheet";

export function Customers({ open }: { open?: string }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [list, setList] = useState<Customer[] | null>(null);
  const [servers, setServers] = useState<ServerView[]>([]);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setBusy(true);
    try {
      const [c, s] = await Promise.all([api.customers(), api.servers()]);
      setList(c);
      setServers(s);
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
    const every = setInterval(() => document.visibilityState === "visible" && load(), 20000);
    return () => clearInterval(every);
  }, [load]);

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (list ?? [])
      .filter((c) => !q || c.name.toLowerCase().includes(q) || (c.note ?? "").toLowerCase().includes(q))
      .sort((a, b) => a.name.localeCompare(b.name));
  }, [list, query]);
  const opened = list?.find((c) => c.id === open);
  const replace = (c: Customer) => setList((l) => (l ?? []).map((o) => (o.id === c.id ? c : o)));

  return (
    <section className="screen">
      <div className="screen-head">
        <div>
          <h1>{t("customers")}</h1>
          <p className="quiet small">{t("customersHelp")}</p>
        </div>
        <div className="row">
          <button onClick={load} disabled={busy} aria-label={t("refresh")} className="icon ghost">
            <svg viewBox="0 0 24 24" aria-hidden="true" className={busy ? "spin" : undefined}>
              <path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v4h-4" />
            </svg>
          </button>
          <button className="primary" onClick={() => setAdding(true)} disabled={servers.length === 0}>
            {t("addCustomer")}
          </button>
        </div>
      </div>
      <ErrorLine text={error} />
      {list && servers.length === 0 && <p className="empty-ways">{t("customersNoServers")}</p>}
      {list && list.length > 6 && (
        <input className="search" type="search" placeholder={t("search")} aria-label={t("search")} value={query} onChange={(e) => setQuery(e.target.value)} />
      )}
      {list && list.length === 0 && servers.length > 0 && <p className="quiet">{t("noCustomers")}</p>}
      <ul className="users">
        {shown.map((c) => (
          <li key={c.id}>
            <a className="user-row" href={href({ screen: "customers", id: c.id })} data-state={c.state}>
              <div className="user-top">
                <strong dir="ltr">{c.name}</strong>
                <StateWord state={c.state} />
              </div>
              <Meter used={c.used} quota={c.quota} state={c.state} />
              <div className="user-bottom">
                <span>
                  {c.quota > 0
                    ? t("usedOf", { used: fmt.bytes(lang, c.used), quota: fmt.bytes(lang, c.quota) })
                    : t("usedNoLimit", { used: fmt.bytes(lang, c.used) })}
                </span>
                <span>
                  <Ends at={c.expires_at} state={c.state} />
                </span>
              </div>
              <div className="user-note">
                <span className={(c.online?.length ?? 0) > 0 ? "live" : undefined}>
                  {c.devices ? t("devicesOf", { n: fmt.number(lang, c.online?.length ?? 0), of: fmt.number(lang, c.devices) }) : t("devicesOn", { n: fmt.number(lang, c.online?.length ?? 0) })}
                  {(c.online?.length ?? 0) > 0 && <> · <WaysOf online={c.online!} /></>}
                </span>
                <span>{c.on.map((o) => o.name).join("، ")}</span>
              </div>
            </a>
          </li>
        ))}
      </ul>

      {adding && (
        <AddCustomer
          servers={servers}
          onClose={() => setAdding(false)}
          onAdded={(c) => {
            setAdding(false);
            setList((l) => [...(l ?? []), c]);
            go({ screen: "customers", id: c.id });
          }}
        />
      )}
      {opened && (
        <CustomerSheet
          customer={opened}
          servers={servers}
          onClose={() => go({ screen: "customers" })}
          onChanged={replace}
          onRemoved={(id) => {
            setList((l) => (l ?? []).filter((o) => o.id !== id));
            go({ screen: "customers" }, true);
          }}
        />
      )}
    </section>
  );
}

// WaysOf names the kinds of way a user's devices are connected over.
export function WaysOf({ online }: { online: Online[] }) {
  const ways = [...new Set(online.flatMap((o) => o.ways))].map((w) => w.toUpperCase());
  return <bdi dir="ltr">{ways.join(" · ")}</bdi>;
}

// OnlineList says each device that is connected: where, over what, since.
export function OnlineList({ online }: { online: Online[] }) {
  const { lang, t } = useLang();
  if (online.length === 0) return <p className="quiet small">{t("nobodyOnline")}</p>;
  return (
    <ul className="plain-list online-list">
      {online.map((o, i) => (
        <li key={`${o.server ?? ""}-${o.device}-${i}`} className="item">
          <div>
            <strong>
              <WaysOf online={[o]} />
            </strong>
            {o.server && <span className="tag">{o.server}</span>}
            <p className="quiet small">
              <bdi dir="ltr">{(o.from ?? []).join(", ") || "—"}</bdi> · {t("onlineSince", { time: fmt.time(lang, new Date(o.since)) })}
            </p>
          </div>
          <span className="quiet small" dir="ltr">
            #{o.device}
          </span>
        </li>
      ))}
    </ul>
  );
}

function ServerChoice(props: { servers: ServerView[]; chosen: string[]; onChange: (ids: string[]) => void }) {
  const { t } = useLang();
  return (
    <fieldset className="choices">
      <legend>{t("onServers")}</legend>
      {props.servers.map((s) => (
        <label key={s.id} className="check">
          <input
            type="checkbox"
            checked={props.chosen.includes(s.id)}
            onChange={(e) => props.onChange(e.target.checked ? [...props.chosen, s.id] : props.chosen.filter((x) => x !== s.id))}
          />
          <span>{s.name}</span>
        </label>
      ))}
    </fieldset>
  );
}

function AddCustomer(props: { servers: ServerView[]; onClose: () => void; onAdded: (c: Customer) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [quota, setQuota] = useState("50");
  const [days, setDays] = useState("30");
  const [devices, setDevices] = useState("2");
  const [note, setNote] = useState("");
  const [chosen, setChosen] = useState(() => props.servers.map((s) => s.id));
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
        await api.addCustomer({
          name: name.trim(),
          quota: fmt.quotaInput(quota) || undefined,
          days: Number.isFinite(d) && d > 0 ? d : undefined,
          devices: Number.isFinite(n) && n > 0 ? n : undefined,
          note: note.trim() || undefined,
          servers: chosen,
        }),
      );
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("addCustomer")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("name")} hint={t("userNameHelp")} value={name} onChange={setName} dir="ltr" required />
        <div className="pair">
          <Field label={t("quota")} hint={t("quotaHelp")} value={quota} onChange={setQuota} dir="ltr" placeholder={t("quotaPlaceholder")} />
          <Field label={t("days")} hint={t("daysHelp")} value={days} onChange={setDays} dir="ltr" inputMode="numeric" placeholder={t("daysPlaceholder")} />
        </div>
        <Field label={t("devices")} hint={t("devicesHelp")} value={devices} onChange={setDevices} dir="ltr" inputMode="numeric" />
        <ServerChoice servers={props.servers} chosen={chosen} onChange={setChosen} />
        <Field label={`${t("note")} (${t("optional")})`} value={note} onChange={setNote} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !name.trim() || chosen.length === 0}>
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

type Asking = null | "quota" | "end" | "devices" | "note" | "servers" | "reset" | "newKey" | "remove";

function CustomerSheet(props: {
  customer: Customer;
  servers: ServerView[];
  onClose: () => void;
  onChanged: (c: Customer) => void;
  onRemoved: (id: string) => void;
}) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [cu, setCu] = useState(props.customer);
  const [asking, setAsking] = useState<Asking>(null);
  const [chosen, setChosen] = useState(props.customer.servers);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  // The list does not carry the link: the customer is asked for whole.
  useEffect(() => {
    api.customer(props.customer.id).then(
      (c) => setCu(c),
      (e) => setError(errorText(e)),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.customer.id]);

  const change = async (c: CustomerChange) => {
    setBusy(true);
    setError("");
    try {
      const next = await api.changeCustomer(cu.id, c);
      setCu(next);
      props.onChanged(next);
      setAsking(null);
    } catch (e) {
      setError(errorText(e));
      throw e;
    } finally {
      setBusy(false);
    }
  };
  const quietly = (c: CustomerChange) => change(c).catch(() => {});
  // A certificate of the panel's own is pinned in the address, for the
  // app; browsers leave the part after # alone.
  const page = location.origin + cu.page + (cu.pin ? "#pin=" + cu.pin : "");

  return (
    <Sheet title={cu.name} onClose={props.onClose} wide>
      <div className="user-sheet">
        <div className="user-summary">
          <div className="user-top">
            <StateWord state={cu.state} />
            <span className="quiet">
              <Ends at={cu.expires_at} state={cu.state} />
            </span>
          </div>
          <Meter used={cu.used} quota={cu.quota} state={cu.state} />
          <p className="user-bottom">
            <span>
              {cu.quota > 0
                ? t("usedOf", { used: fmt.bytes(lang, cu.used), quota: fmt.bytes(lang, cu.quota) })
                : t("usedNoLimit", { used: fmt.bytes(lang, cu.used) })}
            </span>
            <span className="quiet">
              {t("down")} {fmt.bytes(lang, cu.down)} · {t("up")} {fmt.bytes(lang, cu.up)}
            </span>
          </p>
          {cu.note && <p className="note">{cu.note}</p>}
        </div>

        <section className="routing-part">
          <div className="part-head">
            <h3>{cu.devices ? t("devicesOf", { n: fmt.number(lang, cu.online?.length ?? 0), of: fmt.number(lang, cu.devices) }) : t("devicesOn", { n: fmt.number(lang, cu.online?.length ?? 0) })}</h3>
          </div>
          <OnlineList online={cu.online ?? []} />
        </section>

        <section className="routing-part">
          <div className="part-head">
            <h3>{t("onServers")}</h3>
          </div>
          <ul className="plain-list">
            {cu.on.map((o) => (
              <li key={o.id} className="item">
                <div>
                  <a href={href({ screen: "server", id: o.id })}>{o.name || o.id}</a>
                  {o.error && <p className="way-error small">{o.error}</p>}
                </div>
                <span className="quiet">{fmt.bytes(lang, o.used)}</span>
              </li>
            ))}
          </ul>
        </section>

        {cu.link ? (
          <div className="user-link">
            <Qr text={cu.link} />
            <LinkBox link={cu.link} />
          </div>
        ) : (
          <p className="quiet">{t("noLinkYetCustomer")}</p>
        )}

        <section className="routing-part">
          <div className="part-head">
            <h3>{t("customerPage")}</h3>
          </div>
          <p className="quiet small">{t("customerPageHelp")}</p>
          <LinkBox link={page} />
        </section>

        <ErrorLine text={error} />

        <div className="actions">
          <button disabled={busy} onClick={() => quietly({ add_days: 30 })}>
            {t("add30")}
          </button>
          <button disabled={busy} onClick={() => setAsking("quota")}>
            {t("setQuota")}
          </button>
          <button disabled={busy} onClick={() => setAsking("end")}>
            {t("setEnd")}
          </button>
          <button disabled={busy} onClick={() => setAsking("devices")}>
            {t("setDevices")}
          </button>
          <button disabled={busy} onClick={() => setAsking("servers")}>
            {t("setServers")}
          </button>
          <button disabled={busy} onClick={() => setAsking("note")}>
            {t("setNote")}
          </button>
          <button disabled={busy} onClick={() => quietly({ disabled: !cu.disabled })}>
            {cu.disabled ? t("turnOn") : t("turnOff")}
          </button>
          <button disabled={busy} onClick={() => setAsking("reset")}>
            {t("resetUsage")}
          </button>
          <button disabled={busy} onClick={() => setAsking("newKey")}>
            {t("newKey")}
          </button>
          <button disabled={busy} className="danger" onClick={() => setAsking("remove")}>
            {t("remove")}
          </button>
        </div>

        {asking === "quota" && (
          <OneField
            label={t("quota")}
            hint={t("quotaHelp")}
            start={cu.quota > 0 ? String(cu.quota / 1e9) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => change({ quota: fmt.quotaInput(v) || "0" })}
          />
        )}
        {asking === "end" && (
          <OneField
            label={t("endDate")}
            hint={t("endDateHelp")}
            type="date"
            start={cu.expires_at ? cu.expires_at.slice(0, 10) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => change({ expires: v.trim() })}
          />
        )}
        {asking === "devices" && (
          <OneField
            label={t("devices")}
            hint={t("devicesHelp")}
            start={cu.devices ? String(cu.devices) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => {
              const n = parseInt(fmt.digitsInput(v), 10);
              return change({ devices: Number.isFinite(n) && n > 0 ? n : 0 });
            }}
          />
        )}
        {asking === "note" && <OneField label={t("note")} start={cu.note ?? ""} onCancel={() => setAsking(null)} onSave={(v) => change({ note: v.trim() })} />}
        {asking === "servers" && (
          <form
            className="form inline-form"
            onSubmit={(e) => {
              e.preventDefault();
              quietly({ servers: chosen });
            }}
          >
            <ServerChoice servers={props.servers} chosen={chosen} onChange={setChosen} />
            <p className="quiet small">{t("serversChangeHelp")}</p>
            <div className="row">
              <button className="primary" type="submit" disabled={busy || chosen.length === 0}>
                {t("save")}
              </button>
              <button type="button" onClick={() => setAsking(null)} disabled={busy}>
                {t("cancel")}
              </button>
            </div>
          </form>
        )}
        {asking === "reset" && <Confirm text={t("resetConfirm", { name: cu.name })} onNo={() => setAsking(null)} onYes={() => change({ reset: true })} />}
        {asking === "newKey" && <Confirm text={t("customerNewKeyConfirm", { name: cu.name })} onNo={() => setAsking(null)} onYes={() => change({ new_key: true })} />}
        {asking === "remove" && (
          <Confirm
            danger
            text={t("removeCustomerConfirm", { name: cu.name })}
            onNo={() => setAsking(null)}
            onYes={async () => {
              await api.removeCustomer(cu.id);
              props.onRemoved(cu.id);
            }}
          />
        )}
      </div>
    </Sheet>
  );
}
