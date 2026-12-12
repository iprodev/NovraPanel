// SPDX-License-Identifier: AGPL-3.0-or-later
// Customers: one person on as many servers as they are given, with one
// link that reaches them all, one quota, one end and one number of
// devices; what they use on every server counted together. The list says
// who needs something done first; one customer's page gives their link
// and changes them one gigabyte, one day, one device at a time.

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, type Customer, type CustomerChange, type Online, type Plan, type ServerView } from "./api";
import { go, href } from "./App";
import * as fmt from "./format";
import type { Key, Lang } from "./i18n";
import {
  Actions,
  Bar,
  Chevron,
  Confirm,
  CopyButton,
  ErrorLine,
  Field,
  Head,
  Icon,
  LinkBox,
  MoreIcon,
  Qr,
  SaveBar,
  Sheet,
  Stepper,
  Switch,
  Tag,
  useErrorText,
  useLang,
  useWide,
} from "./ui";

type T = (key: Key, vars?: Record<string, string | number>) => string;
type Filter = "all" | "soon" | "ended" | "off" | "online";

// Look is how a customer stands, as the list shows it.
interface Look {
  tag?: { kind: "live" | "warn" | "bad" | "off"; text: string };
  level?: "warn" | "bad" | "off";
  rank: number;
  soon: boolean;
  ended: boolean;
  off: boolean;
  online: number;
  share: number;
}

function lookOf(c: Customer, t: T, lang: Lang): Look {
  const online = c.online?.length ?? 0;
  const share = c.quota > 0 ? c.used / c.quota : 0;
  const left = c.expires_at ? fmt.daysLeft(c.expires_at) : null;
  const off = !!c.disabled || c.state === "disabled";
  const ended = c.state === "expired" || c.state === "used up";
  const soon = !off && !ended && ((left !== null && left >= 0 && left <= 3) || (c.quota > 0 && share >= 0.9));
  let tag: Look["tag"];
  if (off) tag = { kind: "off", text: t("disabled") };
  else if (c.state === "used up") tag = { kind: "bad", text: t("usedUpTag") };
  else if (c.state === "expired") tag = { kind: "bad", text: t("expiredTag") };
  else if (soon) tag = { kind: "warn", text: t("soonTag") };
  else if (online > 0) tag = { kind: "live", text: t("onlineN", { n: fmt.number(lang, online) }) };
  const level = ended ? "bad" : off ? "off" : soon && share >= 0.9 ? "warn" : undefined;
  return { tag, level, rank: ended ? 0 : soon ? 1 : off ? 3 : 2, soon, ended, off, online, share };
}

function usageText(c: Customer, t: T, lang: Lang): string {
  return c.quota > 0 ? fmt.pair(lang, c.used, c.quota, t("of")) : t("usedNoLimit", { used: fmt.bytes(lang, c.used) });
}

function endText(c: Customer, t: T, lang: Lang): string {
  if (!c.expires_at) return t("noEnd");
  const left = fmt.daysLeft(c.expires_at);
  if (left < 0) return t("endedOn", { date: fmt.dayMonth(lang, new Date(c.expires_at)) });
  if (left <= 1) return t("oneDayLeft");
  return t("daysLeft", { n: fmt.number(lang, left) });
}

export function Customers({ open, server }: { open?: string; server?: string }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const wide = useWide();
  const [list, setList] = useState<Customer[] | null>(null);
  const [servers, setServers] = useState<ServerView[]>([]);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");

  const load = useCallback(async () => {
    try {
      const [c, s] = await Promise.all([api.customers(), api.servers()]);
      setList(c);
      setServers(s);
      setError("");
    } catch (e) {
      setError(errorText(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    load();
    const every = setInterval(() => document.visibilityState === "visible" && load(), 20000);
    return () => clearInterval(every);
  }, [load]);

  const looks = useMemo(() => new Map((list ?? []).map((c) => [c.id, lookOf(c, t, lang)])), [list, lang]); // eslint-disable-line react-hooks/exhaustive-deps
  const counts = useMemo(() => {
    const all = (list ?? []).filter((c) => !server || c.servers.includes(server)).map((c) => looks.get(c.id)!);
    return { all: all.length, soon: all.filter((l) => l.soon).length, ended: all.filter((l) => l.ended).length, off: all.filter((l) => l.off).length, online: all.filter((l) => l.online > 0).length };
  }, [looks, list, server]);
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (list ?? [])
      .filter((c) => !server || c.servers.includes(server))
      .filter((c) => !q || c.name.toLowerCase().includes(q) || (c.note ?? "").toLowerCase().includes(q))
      .filter((c) => {
        const l = looks.get(c.id)!;
        return filter === "all" || (filter === "soon" && l.soon) || (filter === "ended" && l.ended) || (filter === "off" && l.off) || (filter === "online" && l.online > 0);
      })
      .sort((a, b) => looks.get(a.id)!.rank - looks.get(b.id)!.rank || a.name.localeCompare(b.name));
  }, [list, looks, query, filter, server]);

  const opened = list?.find((c) => c.id === open);
  const replace = (c: Customer) => setList((l) => (l ?? []).map((o) => (o.id === c.id ? c : o)));
  const detail =
    open === "new" ? (
      <NewCustomer
        servers={servers}
        wide={wide}
        onAdded={(c) => {
          setList((l) => [...(l ?? []), c]);
          go({ screen: "customers", id: c.id }, true);
        }}
      />
    ) : opened ? (
      <CustomerPage
        key={opened.id}
        customer={opened}
        servers={servers}
        wide={wide}
        onChanged={replace}
        onRemoved={(id) => {
          setList((l) => (l ?? []).filter((o) => o.id !== id));
          go({ screen: "customers" }, true);
        }}
      />
    ) : open && list ? (
      <section className="screen">
        <Head title={t("customers")} back="#/" />
        <p className="quiet">{t("noSuchCustomer")}</p>
      </section>
    ) : null;

  if (open && !wide) return detail;

  const filters: [Filter, Key][] = [
    ["all", "filterAll"],
    ["soon", "filterSoon"],
    ["ended", "filterEnded"],
    ["off", "filterOff"],
    ["online", "filterOnline"],
  ];
  const onServer = server ? servers.find((s) => s.id === server) : undefined;
  return (
    <div className={detail ? "split open" : "split"}>
      <section className="screen list-screen">
        <Head title={t("customers")}>
          <a className="button primary" href={href({ screen: "customers", id: "new" })} aria-disabled={servers.length === 0 || undefined}>
            <Icon name="plus" />
            {wide ? t("addCustomer") : t("add")}
          </a>
        </Head>
        <ErrorLine text={error} />
        {list && servers.length === 0 && (
          <div className="empty">
            <h2>{t("noServers")}</h2>
            <p>{t("customersNoServers")}</p>
            <a className="button primary" href={href({ screen: "servers" })}>
              {t("addServer")}
            </a>
          </div>
        )}
        {list && list.length > 0 && (
          <>
            <div className="search-box">
              <Icon name="search" />
              <input className="search" type="search" placeholder={t("searchCustomers")} aria-label={t("searchCustomers")} value={query} onChange={(e) => setQuery(e.target.value)} />
            </div>
            <div className="chips" role="group" aria-label={t("show")}>
              {onServer && (
                <a className="button" href="#/" aria-label={t("notOnlyServer", { name: onServer.name })}>
                  {t("onServer", { name: onServer.name })}
                  <Icon name="close" className="x" />
                </a>
              )}
              {filters.map(([f, word]) =>
                f !== "all" && counts[f] === 0 && filter !== f ? null : (
                  <button key={f} aria-pressed={filter === f} onClick={() => setFilter(f)}>
                    {t(word)} {fmt.number(lang, counts[f])}
                  </button>
                ),
              )}
            </div>
          </>
        )}
        {list === null && !error && <p className="quiet">{t("loading")}</p>}
        {list && list.length === 0 && servers.length > 0 && (
          <div className="empty">
            <h2>{t("noCustomers")}</h2>
            <p>{t("customersHelp")}</p>
            <a className="button primary" href={href({ screen: "customers", id: "new" })}>
              {t("addCustomer")}
            </a>
          </div>
        )}
        {list && list.length > 0 && shown.length === 0 && <p className="quiet">{t("noMatch")}</p>}
        {shown.length > 0 &&
          (wide ? (
            <CustomerTable list={shown} looks={looks} open={open} servers={servers} />
          ) : (
            <ul className="group">
              {shown.map((c) => (
                <li key={c.id}>
                  <CustomerRow c={c} look={looks.get(c.id)!} />
                </li>
              ))}
            </ul>
          ))}
      </section>
      {detail && <aside className="detail">{detail}</aside>}
    </div>
  );
}

function CustomerRow({ c, look }: { c: Customer; look: Look }) {
  const { lang, t } = useLang();
  return (
    <a className="customer-row" href={href({ screen: "customers", id: c.id })} data-off={look.off || undefined}>
      <span className="top">
        <span className="name">
          <bdi dir="ltr">{c.name}</bdi>
        </span>
        {look.tag && <Tag kind={look.tag.kind}>{look.tag.text}</Tag>}
      </span>
      {c.quota > 0 && <Bar share={look.share} level={look.level} />}
      <span className="line">
        {usageText(c, t, lang)}
        {t("comma")}
        {endText(c, t, lang)}
      </span>
    </a>
  );
}

function CustomerTable({ list, looks, open, servers }: { list: Customer[]; looks: Map<string, Look>; open?: string; servers: ServerView[] }) {
  const { lang, t } = useLang();
  const names = new Map(servers.map((s) => [s.id, s.name]));
  return (
    <table className="t">
      <thead>
        <tr>
          <th scope="col" style={{ width: "24%" }}>
            {t("name")}
          </th>
          <th scope="col" style={{ width: "26%" }}>
            {t("usage")}
          </th>
          <th scope="col" style={{ width: "16%" }}>
            {t("end")}
          </th>
          <th scope="col" style={{ width: "12%" }}>
            {t("devicesOnline")}
          </th>
          <th scope="col" className="col-servers" style={{ width: "22%" }}>
            {t("servers")}
          </th>
        </tr>
      </thead>
      <tbody>
        {list.map((c) => {
          const l = looks.get(c.id)!;
          const soonEnd = c.expires_at && !l.off && !l.ended && fmt.daysLeft(c.expires_at) <= 3;
          return (
            <tr key={c.id} aria-current={c.id === open ? "true" : undefined} onClick={() => go({ screen: "customers", id: c.id })}>
              <th scope="row">
                <span className="name-cell">
                  <a href={href({ screen: "customers", id: c.id })} dir="ltr" onClick={(e) => e.stopPropagation()}>
                    {c.name}
                  </a>
                  {l.tag && l.tag.kind !== "live" && l.tag.kind !== "warn" && <Tag kind={l.tag.kind}>{l.tag.text}</Tag>}
                </span>
              </th>
              <td>
                <span className="use-cell">
                  <span>{usageText(c, t, lang)}</span>
                  {c.quota > 0 && <Bar share={l.share} level={l.level} />}
                </span>
              </td>
              <td className={soonEnd ? "warn-ink nowrap" : l.ended ? "bad-ink nowrap" : "nowrap"}>{endText(c, t, lang)}</td>
              <td className={l.online > 0 ? "live-ink nowrap" : "quiet nowrap"}>
                {c.devices ? t("nOfM", { n: fmt.number(lang, l.online), of: fmt.number(lang, c.devices) }) : fmt.number(lang, l.online)}
              </td>
              <td className="quiet col-servers">
                {c.servers.map((id, i) => (
                  <span key={id}>
                    {i > 0 && t("comma")}
                    <bdi>{names.get(id) ?? id}</bdi>
                  </span>
                ))}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

// The three numbers of a customer, as the page changes them: a quota in
// GB (null, none), days left (null, no end), devices (null, any number).
interface Numbers {
  gb: number | null;
  days: number | null;
  devices: number | null;
}

function numbersOf(c: Customer): Numbers {
  return {
    gb: c.quota > 0 ? Math.round((c.quota / 1e9) * 100) / 100 : null,
    days: c.expires_at ? Math.max(0, fmt.daysLeft(c.expires_at)) : null,
    devices: c.devices && c.devices > 0 ? c.devices : null,
  };
}

// endFor is when a customer's time ends with days left: their end moved
// by as many days as were added or taken, or from now if it had passed
// or there was none.
function endFor(c: Customer, was: number | null, days: number | null): Date | null {
  if (days === null) return null;
  const now = Date.now();
  const end = c.expires_at ? new Date(c.expires_at).getTime() : 0;
  if (was !== null && end > now) return new Date(end + (days - was) * 86400000);
  return new Date(now + days * 86400000);
}

const iso = (d: Date) => d.toISOString().replace(/\.\d+Z$/, "Z");

function CustomerPage(props: { customer: Customer; servers: ServerView[]; wide: boolean; onChanged: (c: Customer) => void; onRemoved: (id: string) => void }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [cu, setCu] = useState(props.customer);
  const base = numbersOf(cu);
  const [draft, setDraft] = useState<Numbers>(base);
  const [asking, setAsking] = useState<"" | "more" | "rename" | "servers" | "note" | "page" | "online" | "reset" | "newKey" | "remove">("");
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
  // What the list learns (what is used, who is online) comes here too,
  // the link kept.
  useEffect(() => {
    setCu((was) => ({ ...props.customer, link: props.customer.link ?? was.link, page: props.customer.page || was.page, pin: props.customer.pin ?? was.pin }));
  }, [props.customer]);

  const change = async (c: CustomerChange) => {
    setBusy(true);
    setError("");
    try {
      const next = await api.changeCustomer(cu.id, c);
      setCu(next);
      setDraft(numbersOf(next));
      props.onChanged(next);
      setAsking("");
    } catch (e) {
      setError(errorText(e));
      throw e;
    } finally {
      setBusy(false);
    }
  };
  const quietly = (c: CustomerChange) => change(c).catch(() => {});

  const look = lookOf(cu, t, lang);
  const online = cu.online?.length ?? 0;
  const changedGb = draft.gb !== base.gb;
  const changedDays = draft.days !== base.days;
  const changedDevices = draft.devices !== base.devices;
  const dirty = changedGb || changedDays || changedDevices;
  const end = changedDays ? endFor(cu, base.days, draft.days) : cu.expires_at ? new Date(cu.expires_at) : null;
  const gbWord = (v: number | null) => (v === null ? t("unlimited") : fmt.plain(lang, v, 2));
  const daysWord = (v: number | null) => (v === null ? t("noEnd") : fmt.number(lang, v));
  const devWord = (v: number | null) => (v === null ? t("anyNumber") : fmt.number(lang, v));
  const lines = [
    changedGb && `${t("quota")} ${gbWord(base.gb)} ${t("arrow")} ${gbWord(draft.gb)}${draft.gb !== null ? " " + t("gb") : ""}`,
    changedDays && `${t("daysLeftLabel")} ${daysWord(base.days)} ${t("arrow")} ${daysWord(draft.days)}`,
    changedDevices && `${t("devicesTogether")} ${devWord(base.devices)} ${t("arrow")} ${devWord(draft.devices)}`,
  ].filter(Boolean) as string[];

  const save = () => {
    const c: CustomerChange = {};
    if (changedGb) c.quota = draft.gb === null ? "0" : `${draft.gb}GB`;
    if (changedDays) {
      const e = endFor(cu, base.days, draft.days);
      c.expires = e ? iso(e) : "";
    }
    if (changedDevices) c.devices = draft.devices ?? 0;
    quietly(c);
  };

  const page = location.origin + cu.page + (cu.pin ? "#pin=" + cu.pin : "");
  const names = new Map(props.servers.map((s) => [s.id, s.name]));
  const shareGb = draft.gb ? cu.used / (draft.gb * 1e9) : 0;
  return (
    <section className="screen">
      <Head title={cu.name} titleDir="ltr" back={props.wide ? undefined : "#/"}>
        <button className="icon" aria-label={t("more")} onClick={() => setAsking("more")}>
          <MoreIcon />
        </button>
        {props.wide && (
          <a className="button icon" href="#/" aria-label={t("close")}>
            <Icon name="close" />
          </a>
        )}
      </Head>

      <div className="group share">
        {cu.link ? <Qr text={cu.link} size={props.wide ? 104 : 112} /> : null}
        <div className="actions">
          {online > 0 ? (
            <button className="link-button" style={{ alignSelf: "flex-start", textDecoration: "none" }} onClick={() => setAsking("online")}>
              <Tag kind="live">{t("onlineDevices", { n: fmt.number(lang, online) })}</Tag>
            </button>
          ) : look.tag && look.tag.kind !== "live" ? (
            <span>
              <Tag kind={look.tag.kind}>{look.tag.text}</Tag>
            </span>
          ) : (
            <span className="quiet small">{t("activeNobody")}</span>
          )}
          {cu.link ? <CopyButton text={cu.link} label={t("copyLink")} className="primary" icon /> : <p className="quiet small">{t("noLinkYetCustomer")}</p>}
          <button onClick={() => setAsking("page")}>
            <Icon name="page" />
            {t("customerPageShort")}
          </button>
        </div>
      </div>

      <ul className="group" aria-label={t("account")}>
        <li className="item stack">
          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            <span className="what">
              <span className="title">{t("quota")}</span>
            </span>
            <Stepper
              label={t("quotaGb")}
              value={draft.gb}
              onChange={(v) => setDraft((d) => ({ ...d, gb: v === 0 ? null : v }))}
              unit={t("gb")}
              empty={t("unlimited")}
              more={t("oneGbMore")}
              less={t("oneGbLess")}
              fromEmpty={Math.max(1, Math.ceil(cu.used / 1e9) + 1)}
              decimals={2}
              changed={changedGb}
            />
          </div>
          {draft.gb !== null && <Bar share={shareGb} level={shareGb >= 1 ? "bad" : shareGb >= 0.9 ? "warn" : undefined} />}
          <span className="sub">{draft.gb !== null ? fmt.pair(lang, cu.used, draft.gb * 1e9, t("of")) + " " + t("usedWord") : t("usedSoFar", { used: fmt.bytes(lang, cu.used) })}</span>
        </li>
        <li className="item">
          <span className="what">
            <span className="title">{t("daysLeftLabel")}</span>
            <span className={changedDays ? "sub live-ink" : "sub"} style={changedDays ? { fontWeight: 700 } : undefined}>
              {end ? (end.getTime() <= Date.now() ? t("endedOn", { date: fmt.dayMonth(lang, end) }) : t("until", { date: fmt.dayMonth(lang, end) })) : t("noEnd")}
            </span>
          </span>
          <Stepper
            label={t("daysLeftLabel")}
            value={draft.days}
            onChange={(v) => setDraft((d) => ({ ...d, days: v }))}
            unit={t("dayUnit")}
            empty={t("noEnd")}
            more={t("oneDayMore")}
            less={t("oneDayLess")}
            fromEmpty={30}
            min={0}
            max={3650}
            changed={changedDays}
          />
        </li>
        <li className="item">
          <span className="what">
            <span className="title">{t("devicesTogether")}</span>
            <span className="sub">{online > 0 ? t("onlineNow", { n: fmt.number(lang, online) }) : t("nobodyOnline")}</span>
          </span>
          <Stepper
            label={t("devicesTogether")}
            value={draft.devices}
            onChange={(v) => setDraft((d) => ({ ...d, devices: v === 0 ? null : v }))}
            unit={t("deviceUnit")}
            empty={t("anyNumber")}
            more={t("oneDeviceMore")}
            less={t("oneDeviceLess")}
            fromEmpty={1}
            max={100}
            changed={changedDevices}
          />
        </li>
        <li>
          <button className="item" onClick={() => setAsking("servers")}>
            <span className="what">
              <span className="title">{t("servers")}</span>
            </span>
            <span className="value">
              {cu.servers.map((id, i) => (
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
            <span className="value">{cu.note || t("none")}</span>
            <Chevron />
          </button>
        </li>
      </ul>

      <ErrorLine text={error} />

      <ul className="group">
        <li>
          <button className="item" onClick={() => setAsking("reset")} disabled={busy || cu.used === 0}>
            <span className="what">
              <span className="title">{t("resetUsage")}</span>
            </span>
            <span className="value small">{t("resetWhat", { used: fmt.bytes(lang, cu.used) })}</span>
          </button>
        </li>
        <li>
          <button className="item" onClick={() => quietly({ disabled: !cu.disabled })} disabled={busy}>
            <span className="what">
              <span className="title">{cu.disabled ? t("turnOn") : t("turnOff")}</span>
            </span>
            <span className="value small">{cu.disabled ? t("turnOnWhat") : t("turnOffWhat")}</span>
          </button>
        </li>
        <li>
          <button className="item danger-row" onClick={() => setAsking("remove")} disabled={busy}>
            {t("removeName", { name: cu.name })}
          </button>
        </li>
      </ul>

      {dirty && <SaveBar lines={lines} busy={busy} onSave={save} onCancel={() => setDraft(base)} />}

      {asking === "more" && (
        <Actions
          title={cu.name}
          titleDir="ltr"
          onClose={() => setAsking("")}
          items={[
            { label: t("rename"), onClick: () => setAsking("rename") },
            { label: t("newKey"), sub: t("newKeyWhat"), onClick: () => setAsking("newKey") },
          ]}
        />
      )}
      {asking === "rename" && <OneField title={t("rename")} label={t("name")} hint={t("userNameHelp")} start={cu.name} dir="ltr" onClose={() => setAsking("")} onSave={(v) => change({ name: v.trim() })} />}
      {asking === "note" && <OneField title={t("note")} label={t("note")} start={cu.note ?? ""} onClose={() => setAsking("")} onSave={(v) => change({ note: v.trim() })} />}
      {asking === "page" && (
        <Sheet title={t("customerPage")} onClose={() => setAsking("")}>
          <p className="quiet">{t("customerPageHelp")}</p>
          <LinkBox link={page} open />
        </Sheet>
      )}
      {asking === "online" && (
        <Sheet title={t("onlineNow", { n: fmt.number(lang, online) })} onClose={() => setAsking("")}>
          <OnlineList online={cu.online ?? []} />
        </Sheet>
      )}
      {asking === "servers" && <ServersSheet customer={cu} servers={props.servers} busy={busy} onClose={() => setAsking("")} onSave={(ids) => change({ servers: ids })} />}
      {asking === "reset" && (
        <Sheet title={t("resetUsage")} onClose={() => setAsking("")}>
          <Confirm text={t("resetConfirm", { name: cu.name })} onNo={() => setAsking("")} onYes={() => change({ reset: true })} />
        </Sheet>
      )}
      {asking === "newKey" && (
        <Sheet title={t("newKey")} onClose={() => setAsking("")}>
          <Confirm text={t("customerNewKeyConfirm", { name: cu.name })} onNo={() => setAsking("")} onYes={() => change({ new_key: true })} />
        </Sheet>
      )}
      {asking === "remove" && (
        <Sheet title={t("removeName", { name: cu.name })} onClose={() => setAsking("")}>
          <Confirm
            danger
            yes={t("remove")}
            text={t("removeCustomerConfirm", { name: cu.name })}
            onNo={() => setAsking("")}
            onYes={async () => {
              await api.removeCustomer(cu.id);
              props.onRemoved(cu.id);
            }}
          />
        </Sheet>
      )}
    </section>
  );
}

// OneField is one thing typed and kept, in a sheet.
export function OneField(props: { title: string; label: string; hint?: string; start: string; dir?: "ltr" | "auto"; onClose: () => void; onSave: (v: string) => Promise<unknown> }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [v, setV] = useState(props.start);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <Sheet title={props.title} onClose={props.onClose}>
      <form
        className="form"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError("");
          try {
            await props.onSave(v);
          } catch (err) {
            setError(errorText(err));
            setBusy(false);
          }
        }}
      >
        <Field label={props.label} hint={props.hint} value={v} onChange={setV} dir={props.dir} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || v === props.start}>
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

function ServersSheet(props: { customer: Customer; servers: ServerView[]; busy: boolean; onClose: () => void; onSave: (ids: string[]) => Promise<unknown> }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [chosen, setChosen] = useState(props.customer.servers);
  const [error, setError] = useState("");
  const used = new Map(props.customer.on.map((o) => [o.id, o]));
  return (
    <Sheet title={t("servers")} onClose={props.onClose}>
      <ul className="group">
        {props.servers.map((s) => {
          const on = used.get(s.id);
          return (
            <li key={s.id}>
              <label className="item check">
                <input
                  type="checkbox"
                  checked={chosen.includes(s.id)}
                  onChange={(e) => setChosen((c) => (e.target.checked ? [...c, s.id] : c.filter((x) => x !== s.id)))}
                />
                <span className="what">
                  <span className="title">
                    <bdi>{s.name}</bdi>
                  </span>
                  {on?.error ? <span className="sub bad-ink">{on.error}</span> : on ? <span className="sub">{t("usedThere", { used: fmt.bytes(lang, on.used) })}</span> : null}
                </span>
              </label>
            </li>
          );
        })}
      </ul>
      <p className="hint">{t("serversChangeHelp")}</p>
      <ErrorLine text={error} />
      <div className="row">
        <button
          className="primary"
          disabled={props.busy || chosen.length === 0 || chosen.slice().sort().join() === props.customer.servers.slice().sort().join()}
          onClick={() => props.onSave(chosen).catch((e) => setError(errorText(e)))}
        >
          {t("save")}
        </button>
        <button className="ghost" onClick={props.onClose}>
          {t("cancel")}
        </button>
      </div>
    </Sheet>
  );
}

// planLabel is a plan as its chip says it: "1 month, 50 GB".
export function planLabel(p: Plan, t: T, lang: Lang): string {
  const time = p.days === 0 ? t("noEnd") : p.days % 30 === 0 ? t("monthsN", { n: fmt.number(lang, p.days / 30) }) : t("daysN", { n: fmt.number(lang, p.days) });
  const quota = p.quota === 0 ? t("unlimited") : t("gbN", { n: fmt.plain(lang, p.quota / 1e9, 2) });
  return `${time}${t("comma")}${quota}`;
}

function NewCustomer(props: { servers: ServerView[]; wide: boolean; onAdded: (c: Customer) => void }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [name, setName] = useState("");
  const [plans, setPlans] = useState<Plan[] | null>(null);
  const [picked, setPicked] = useState(0);
  const [n, setN] = useState<Numbers>({ gb: 50, days: 30, devices: 2 });
  const [all, setAll] = useState(true);
  const [chosen, setChosen] = useState<string[]>([]);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const pick = (i: number, list: Plan[]) => {
    const p = list[i];
    if (!p) return;
    setPicked(i);
    setN({ gb: p.quota > 0 ? p.quota / 1e9 : null, days: p.days > 0 ? p.days : null, devices: p.devices > 0 ? p.devices : null });
  };
  useEffect(() => {
    api.plans().then(
      (list) => {
        setPlans(list);
        pick(0, list);
      },
      () => setPlans([]),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => setChosen(props.servers.map((s) => s.id)), [props.servers]);

  const servers = all ? props.servers.map((s) => s.id) : chosen;
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      props.onAdded(
        await api.addCustomer({
          name: name.trim(),
          quota: n.gb ? `${n.gb}GB` : undefined,
          days: n.days ?? undefined,
          devices: n.devices ?? undefined,
          note: note.trim() || undefined,
          servers,
        }),
      );
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  const plan = plans?.[picked];
  const same = plan && (plan.quota > 0 ? plan.quota / 1e9 : null) === n.gb && (plan.days || null) === n.days && (plan.devices || null) === n.devices;
  return (
    <section className="screen">
      <Head title={t("newCustomer")} back={props.wide ? undefined : "#/"}>
        {props.wide && (
          <a className="button icon" href="#/" aria-label={t("close")}>
            <Icon name="close" />
          </a>
        )}
      </Head>
      <form
        className="form"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <Field label={t("name")} hint={t("customerNameHelp")} value={name} onChange={setName} dir="ltr" required />

        <div className="field">
          <span className="label">{t("plan")}</span>
          {plans && plans.length > 0 && (
            <div className="chips" role="group" aria-label={t("plans")}>
              {plans.map((p, i) => (
                <button
                  type="button"
                  key={i}
                  aria-pressed={picked === i && !!same}
                  onClick={() => pick(i, plans)}
                  title={p.devices ? t("devicesN", { n: fmt.number(lang, p.devices) }) : t("anyNumber")}
                >
                  {planLabel(p, t, lang)}
                </button>
              ))}
            </div>
          )}
          <ul className="group">
            <li className="item">
              <span className="what">
                <span className="title">{t("quota")}</span>
              </span>
              <Stepper
                label={t("quotaGb")}
                value={n.gb}
                onChange={(v) => setN((x) => ({ ...x, gb: v === 0 ? null : v }))}
                unit={t("gb")}
                empty={t("unlimited")}
                more={t("oneGbMore")}
                less={t("oneGbLess")}
                fromEmpty={50}
                decimals={2}
              />
            </li>
            <li className="item">
              <span className="what">
                <span className="title">{t("days")}</span>
              </span>
              <Stepper
                label={t("days")}
                value={n.days}
                onChange={(v) => setN((x) => ({ ...x, days: v === 0 ? null : v }))}
                unit={t("dayUnit")}
                empty={t("noEnd")}
                more={t("oneDayMore")}
                less={t("oneDayLess")}
                fromEmpty={30}
                max={3650}
              />
            </li>
            <li className="item">
              <span className="what">
                <span className="title">{t("devicesTogether")}</span>
              </span>
              <Stepper
                label={t("devicesTogether")}
                value={n.devices}
                onChange={(v) => setN((x) => ({ ...x, devices: v === 0 ? null : v }))}
                unit={t("deviceUnit")}
                empty={t("anyNumber")}
                more={t("oneDeviceMore")}
                less={t("oneDeviceLess")}
                fromEmpty={1}
                max={100}
              />
            </li>
          </ul>
          <p className="hint">{t("planHelp")}</p>
        </div>

        <ul className="group">
          <li className="item" style={{ paddingInlineEnd: 8 }}>
            <span className="what">
              <span className="title">{t("onAllServers")}</span>
              <span className="sub">
                {props.servers.map((s, i) => (
                  <span key={s.id}>
                    {i > 0 && t("comma")}
                    <bdi>{s.name}</bdi>
                  </span>
                ))}
              </span>
            </span>
            <Switch checked={all} onChange={setAll} label={t("onAllServers")} />
          </li>
          {!all &&
            props.servers.map((s) => (
              <li key={s.id}>
                <label className="item check">
                  <input
                    type="checkbox"
                    checked={chosen.includes(s.id)}
                    onChange={(e) => setChosen((c) => (e.target.checked ? [...c, s.id] : c.filter((x) => x !== s.id)))}
                  />
                  <bdi>{s.name}</bdi>
                </label>
              </li>
            ))}
        </ul>

        <Field label={`${t("note")} (${t("optional")})`} value={note} onChange={setNote} />
        <ErrorLine text={error} />
        <button className="primary wide" type="submit" disabled={busy || !name.trim() || servers.length === 0}>
          {busy ? t("adding") : t("makeAndLink")}
        </button>
      </form>
    </section>
  );
}

// OnlineList says each device that is connected: where, over what, since.
export function OnlineList({ online, who }: { online: (Online & { who?: string })[]; who?: boolean }) {
  const { lang, t } = useLang();
  if (online.length === 0) return <p className="quiet">{t("nobodyOnline")}</p>;
  return (
    <ul className="group">
      {online.map((o, i) => (
        <li key={`${o.server ?? ""}-${o.device}-${i}`} className="item">
          <span className="what">
            <span className="title">
              {who && o.who && (
                <strong dir="ltr">
                  <bdi>{o.who}</bdi>{" "}
                </strong>
              )}
              <WaysOf online={[o]} />
              {o.server && (
                <span className="quiet">
                  {" "}
                  {t("onServer", { name: o.server })}
                </span>
              )}
            </span>
            <span className="sub">
              <bdi dir="ltr">{(o.from ?? []).join(", ") || "—"}</bdi>
              {t("comma")}
              {t("onlineSince", { time: fmt.time(lang, new Date(o.since)) })}
            </span>
          </span>
          <span className="value small" dir="ltr">
            #{o.device}
          </span>
        </li>
      ))}
    </ul>
  );
}

// WaysOf names the kinds of way a user's devices are connected over.
export function WaysOf({ online }: { online: Online[] }) {
  const ways = [...new Set(online.flatMap((o) => o.ways))].map((w) => w.toUpperCase());
  return <bdi dir="ltr">{ways.join(", ")}</bdi>;
}
