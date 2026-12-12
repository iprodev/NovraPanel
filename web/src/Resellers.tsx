// SPDX-License-Identifier: AGPL-3.0-or-later
// Resellers: people who sign in with a name and password of their own and
// keep customers of their own, given a credit of traffic and a number of
// customers at most. Each customer they add takes their quota from the
// credit; what a customer did not use comes back when they go.

import { useCallback, useEffect, useState } from "react";
import { api, type Reseller, type ResellerChange, type ServerView } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import { Bar, Chevron, Confirm, CopyButton, ErrorLine, Field, Head, Icon, SaveBar, Sheet, Stepper, Switch, Tag, useErrorText, useLang } from "./ui";
import { OneField } from "./Customers";

// newPassword is a password to be read off a screen and typed on a phone:
// letters and digits that are not mistaken for one another, in groups.
function newPassword(): string {
  const letters = "abcdefghjkmnpqrstuvwxyz23456789";
  const b = new Uint8Array(16);
  crypto.getRandomValues(b);
  let s = "";
  b.forEach((v, i) => {
    if (i > 0 && i % 4 === 0) s += "-";
    s += letters[v % letters.length];
  });
  return s;
}

export function Resellers({ open }: { open?: string }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [list, setList] = useState<Reseller[] | null>(null);
  const [servers, setServers] = useState<ServerView[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [r, s] = await Promise.all([api.resellers(), api.servers()]);
      setList(r);
      setServers(s);
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  if (open === "new") {
    return (
      <NewReseller
        servers={servers}
        onAdded={(r) => {
          setList((l) => [...(l ?? []), r]);
          go({ screen: "resellers", id: r.id }, true);
        }}
      />
    );
  }
  const opened = list?.find((r) => r.id === open);
  if (open && opened) {
    return (
      <ResellerPage
        key={opened.id}
        reseller={opened}
        servers={servers}
        onChanged={(r) => setList((l) => (l ?? []).map((o) => (o.id === r.id ? r : o)))}
        onRemoved={(id) => {
          setList((l) => (l ?? []).filter((o) => o.id !== id));
          go({ screen: "resellers" }, true);
        }}
      />
    );
  }
  if (open && list) {
    return (
      <section className="screen">
        <Head title={t("resellers")} back={href({ screen: "resellers" })} />
        <p className="quiet">{t("noSuchReseller")}</p>
      </section>
    );
  }
  return (
    <section className="screen">
      <Head title={t("resellers")}>
        <a className="button primary" href={href({ screen: "resellers", id: "new" })}>
          <Icon name="plus" />
          {t("add")}
        </a>
      </Head>
      <ErrorLine text={error} />
      {list === null && !error && <p className="quiet">{t("loading")}</p>}
      {list && list.length === 0 && (
        <div className="empty">
          <h2>{t("noResellers")}</h2>
          <p>{t("resellersHelp")}</p>
          <a className="button primary" href={href({ screen: "resellers", id: "new" })}>
            {t("addReseller")}
          </a>
        </div>
      )}
      {list && list.length > 0 && (
        <>
          <ul className="group">
            {list.map((r) => (
              <li key={r.id}>
                <ResellerRow r={r} />
              </li>
            ))}
          </ul>
          <p className="help">{t("resellersHelp")}</p>
        </>
      )}
    </section>
  );
}

function ResellerRow({ r }: { r: Reseller }) {
  const { lang, t } = useLang();
  const share = r.credit > 0 ? r.given / r.credit : 1;
  return (
    <a className="customer-row" href={href({ screen: "resellers", id: r.id })} data-off={r.disabled || undefined}>
      <span className="top">
        <span className="name">
          <bdi dir="ltr">{r.name}</bdi>
        </span>
        {r.disabled ? <Tag kind="off">{t("disabled")}</Tag> : share >= 0.9 ? <Tag kind="warn">{t("creditLow")}</Tag> : null}
      </span>
      <Bar share={share} level={r.disabled ? "off" : share >= 1 ? "bad" : share >= 0.9 ? "warn" : undefined} />
      <span className="line">
        {t("givenOf", { given: fmt.bytes(lang, r.given), credit: fmt.bytes(lang, r.credit) })}
        {t("comma")}
        {r.max_customers ? t("customersNOfM", { n: fmt.number(lang, r.customers), of: fmt.number(lang, r.max_customers) }) : t("customersN", { n: fmt.number(lang, r.customers) })}
      </span>
    </a>
  );
}

// ServersPick says which servers are chosen: every one (none chosen), or
// those checked.
function ServersPick(props: { servers: ServerView[]; chosen: string[]; onChange: (ids: string[]) => void }) {
  const { t } = useLang();
  const all = props.chosen.length === 0;
  return (
    <ul className="group">
      <li className="item" style={{ paddingInlineEnd: 8 }}>
        <span className="what">
          <span className="title">{t("onAllServers")}</span>
          <span className="sub">{t("resellerAllServersHelp")}</span>
        </span>
        <Switch checked={all} onChange={(v) => props.onChange(v ? [] : props.servers.map((s) => s.id))} label={t("onAllServers")} />
      </li>
      {!all &&
        props.servers.map((s) => (
          <li key={s.id}>
            <label className="item check">
              <input
                type="checkbox"
                checked={props.chosen.includes(s.id)}
                onChange={(e) => {
                  const next = e.target.checked ? [...props.chosen, s.id] : props.chosen.filter((x) => x !== s.id);
                  if (next.length > 0) props.onChange(next);
                }}
              />
              <bdi>{s.name}</bdi>
            </label>
          </li>
        ))}
    </ul>
  );
}

function NewReseller(props: { servers: ServerView[]; onAdded: (r: Reseller) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [password] = useState(newPassword);
  const [gb, setGb] = useState<number | null>(500);
  const [max, setMax] = useState<number | null>(20);
  const [servers, setServers] = useState<string[]>([]);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      props.onAdded(
        await api.addReseller({ name: name.trim(), password, credit: `${gb ?? 0}GB`, max_customers: max ?? 0, servers, note: note.trim() || undefined }),
      );
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <section className="screen">
      <Head title={t("newReseller")} back={href({ screen: "resellers" })} />
      <form
        className="form"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <Field label={t("signInName")} hint={t("customerNameHelp")} value={name} onChange={setName} dir="ltr" required />
        <div className="field">
          <span className="label">{t("password")}</span>
          <div className="group share" style={{ alignItems: "center" }}>
            <code className="ltr" style={{ flex: 1, fontSize: "1.05rem" }}>
              {password}
            </code>
            <CopyButton text={password} label={t("copy")} icon />
          </div>
          <p className="hint">{t("resellerPasswordHelp")}</p>
        </div>
        <ul className="group">
          <li className="item">
            <span className="what">
              <span className="title">{t("credit")}</span>
              <span className="sub">{t("creditHelp")}</span>
            </span>
            <Stepper label={t("credit")} value={gb} onChange={(v) => setGb(v === null ? 0 : v)} unit={t("gb")} empty="0" more={t("oneGbMore")} less={t("oneGbLess")} fromEmpty={100} min={0} decimals={0} />
          </li>
          <li className="item">
            <span className="what">
              <span className="title">{t("maxCustomers")}</span>
            </span>
            <Stepper
              label={t("maxCustomers")}
              value={max}
              onChange={(v) => setMax(v === 0 ? null : v)}
              unit={t("customerUnit")}
              empty={t("anyNumber")}
              more={t("oneMore")}
              less={t("oneLess")}
              fromEmpty={10}
              max={100000}
            />
          </li>
        </ul>
        <ServersPick servers={props.servers} chosen={servers} onChange={setServers} />
        <Field label={`${t("note")} (${t("optional")})`} value={note} onChange={setNote} />
        <ErrorLine text={error} />
        <button className="primary wide" type="submit" disabled={busy || !name.trim()}>
          {busy ? t("adding") : t("addReseller")}
        </button>
      </form>
    </section>
  );
}

function ResellerPage(props: { reseller: Reseller; servers: ServerView[]; onChanged: (r: Reseller) => void; onRemoved: (id: string) => void }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const r = props.reseller;
  const base = { gb: Math.round((r.credit / 1e9) * 100) / 100, max: r.max_customers || null };
  const [draft, setDraft] = useState(base);
  const [asking, setAsking] = useState<"" | "servers" | "note" | "password" | "remove" | "rename">("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const change = async (c: ResellerChange) => {
    setBusy(true);
    setError("");
    try {
      const next = await api.changeReseller(r.id, c);
      props.onChanged(next);
      setDraft({ gb: Math.round((next.credit / 1e9) * 100) / 100, max: next.max_customers || null });
      setAsking("");
      return next;
    } catch (e) {
      setError(errorText(e));
      throw e;
    } finally {
      setBusy(false);
    }
  };
  const changedGb = draft.gb !== base.gb;
  const changedMax = draft.max !== base.max;
  const lines = [
    changedGb && `${t("credit")} ${fmt.plain(lang, base.gb, 2)} ${t("arrow")} ${fmt.plain(lang, draft.gb, 2)} ${t("gb")}`,
    changedMax && `${t("maxCustomers")} ${base.max === null ? t("anyNumber") : fmt.number(lang, base.max)} ${t("arrow")} ${draft.max === null ? t("anyNumber") : fmt.number(lang, draft.max)}`,
  ].filter(Boolean) as string[];
  const credit = draft.gb * 1e9;
  const share = credit > 0 ? r.given / credit : 1;
  const names = new Map(props.servers.map((s) => [s.id, s.name]));
  return (
    <section className="screen">
      <Head title={r.name} titleDir="ltr" back={href({ screen: "resellers" })} />
      {r.disabled && (
        <div className="note">
          <strong>{t("resellerOff")}</strong>
          <span className="small">{t("resellerOffHelp")}</span>
        </div>
      )}
      <ul className="group" aria-label={t("credit")}>
        <li className="item stack">
          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            <span className="what">
              <span className="title">{t("credit")}</span>
            </span>
            <Stepper
              label={t("credit")}
              value={draft.gb}
              onChange={(v) => setDraft((d) => ({ ...d, gb: v ?? 0 }))}
              unit={t("gb")}
              empty="0"
              more={t("oneGbMore")}
              less={t("oneGbLess")}
              fromEmpty={100}
              min={0}
              decimals={2}
              changed={changedGb}
            />
          </div>
          <Bar share={share} level={share >= 1 ? "bad" : share >= 0.9 ? "warn" : undefined} />
          <span className={credit < r.given ? "sub bad-ink" : "sub"}>
            {t("givenOf", { given: fmt.bytes(lang, r.given), credit: fmt.bytes(lang, credit) })}
            {t("comma")}
            {t("leftN", { left: fmt.bytes(lang, Math.max(0, credit - r.given)) })}
          </span>
        </li>
        <li className="item">
          <span className="what">
            <span className="title">{t("maxCustomers")}</span>
            <span className="sub">{t("theyHaveN", { n: fmt.number(lang, r.customers) })}</span>
          </span>
          <Stepper
            label={t("maxCustomers")}
            value={draft.max}
            onChange={(v) => setDraft((d) => ({ ...d, max: v === 0 ? null : v }))}
            unit={t("customerUnit")}
            empty={t("anyNumber")}
            more={t("oneMore")}
            less={t("oneLess")}
            fromEmpty={Math.max(1, r.customers)}
            max={100000}
            changed={changedMax}
          />
        </li>
        <li>
          <a className="item" href={href({ screen: "customers", owner: r.id })}>
            <span className="what">
              <span className="title">{t("theirCustomers")}</span>
              <span className="sub">{t("usedSoFar", { used: fmt.bytes(lang, r.used) })}</span>
            </span>
            <span className="value">{fmt.number(lang, r.customers)}</span>
            <Chevron />
          </a>
        </li>
        <li>
          <button className="item" onClick={() => setAsking("servers")}>
            <span className="what">
              <span className="title">{t("servers")}</span>
            </span>
            <span className="value">
              {!r.servers || r.servers.length === 0
                ? t("allServers")
                : r.servers.map((id, i) => (
                    <span key={id}>
                      {i > 0 && t("comma")}
                      <bdi>{names.get(id) ?? id}</bdi>
                    </span>
                  ))}
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <button className="item" onClick={() => setAsking("note")}>
            <span className="what">
              <span className="title">{t("note")}</span>
            </span>
            <span className="value">{r.note || t("none")}</span>
            <Chevron />
          </button>
        </li>
      </ul>
      {r.spent ? <p className="help">{t("spentHelp", { spent: fmt.bytes(lang, r.spent) })}</p> : null}

      <ErrorLine text={error} />

      <ul className="group">
        <li>
          <button className="item" onClick={() => setAsking("rename")} disabled={busy}>
            <span className="what">
              <span className="title">{t("signInName")}</span>
            </span>
            <span className="value" dir="ltr">
              {r.name}
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <button
            className="item"
            disabled={busy}
            onClick={() => {
              setPassword(newPassword());
              setAsking("password");
            }}
          >
            <span className="what">
              <span className="title">{t("newPasswordFor")}</span>
              <span className="sub">{t("newPasswordForHelp")}</span>
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <button className="item" onClick={() => change({ disabled: !r.disabled }).catch(() => {})} disabled={busy}>
            <span className="what">
              <span className="title">{r.disabled ? t("turnOn") : t("turnOff")}</span>
            </span>
            <span className="value small">{r.disabled ? t("resellerOnWhat") : t("resellerOffWhat")}</span>
          </button>
        </li>
        <li>
          <button className="item danger-row" onClick={() => setAsking("remove")} disabled={busy}>
            {t("removeName", { name: r.name })}
          </button>
        </li>
      </ul>

      {(changedGb || changedMax) && (
        <SaveBar
          lines={lines}
          busy={busy}
          onSave={() => {
            const c: ResellerChange = {};
            if (changedGb) c.credit = `${draft.gb}GB`;
            if (changedMax) c.max_customers = draft.max ?? 0;
            change(c).catch(() => {});
          }}
          onCancel={() => setDraft(base)}
        />
      )}

      {asking === "servers" && <ServersSheet reseller={r} servers={props.servers} busy={busy} onClose={() => setAsking("")} onSave={(ids) => change({ servers: ids })} />}
      {asking === "note" && <OneField title={t("note")} label={t("note")} start={r.note ?? ""} onClose={() => setAsking("")} onSave={(v) => change({ note: v.trim() })} />}
      {asking === "rename" && <OneField title={t("signInName")} label={t("signInName")} hint={t("customerNameHelp")} start={r.name} dir="ltr" onClose={() => setAsking("")} onSave={(v) => change({ name: v.trim() })} />}
      {asking === "password" && (
        <Sheet title={t("newPasswordFor")} onClose={() => setAsking("")}>
          <p className="quiet">{t("newPasswordConfirm", { name: r.name })}</p>
          <div className="group share" style={{ alignItems: "center" }}>
            <code className="ltr" style={{ flex: 1, fontSize: "1.05rem" }}>
              {password}
            </code>
            <CopyButton text={password} label={t("copy")} icon />
          </div>
          <ErrorLine text={error} />
          <div className="row">
            <button className="primary" disabled={busy} onClick={() => change({ password }).catch(() => {})}>
              {t("save")}
            </button>
            <button className="ghost" onClick={() => setAsking("")}>
              {t("cancel")}
            </button>
          </div>
        </Sheet>
      )}
      {asking === "remove" && (
        <Sheet title={t("removeName", { name: r.name })} onClose={() => setAsking("")}>
          <Confirm
            danger
            yes={t("remove")}
            text={t("removeResellerConfirm", { name: r.name, n: fmt.number(lang, r.customers) })}
            onNo={() => setAsking("")}
            onYes={async () => {
              await api.removeReseller(r.id);
              props.onRemoved(r.id);
            }}
          />
        </Sheet>
      )}
    </section>
  );
}

function ServersSheet(props: { reseller: Reseller; servers: ServerView[]; busy: boolean; onClose: () => void; onSave: (ids: string[]) => Promise<unknown> }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [chosen, setChosen] = useState(props.reseller.servers ?? []);
  const [error, setError] = useState("");
  return (
    <Sheet title={t("servers")} onClose={props.onClose}>
      <ServersPick servers={props.servers} chosen={chosen} onChange={setChosen} />
      <p className="hint">{t("resellerServersHelp")}</p>
      <ErrorLine text={error} />
      <div className="row">
        <button className="primary" disabled={props.busy} onClick={() => props.onSave(chosen).catch((e) => setError(errorText(e)))}>
          {t("save")}
        </button>
        <button className="ghost" onClick={props.onClose}>
          {t("cancel")}
        </button>
      </div>
    </Sheet>
  );
}
