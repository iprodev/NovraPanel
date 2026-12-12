// SPDX-License-Identifier: AGPL-3.0-or-later
// A server's ways in, one line each: on or off, and how a try from the
// panel went, with what to do when it failed. A tap gives the rest: its
// port, its settings, taking it away. The server takes each change at
// once, with no restart.

import { useCallback, useEffect, useId, useState, type FormEvent } from "react";
import { ApiError, api, type CheckView, type NewWay, type Way, type WayChange, type WayCheck } from "./api";
import * as fmt from "./format";
import { why } from "./Checks";
import { Chevron, Confirm, ErrorLine, Field, Icon, Sheet, Switch, useErrorText, useLang } from "./ui";
import type { Key } from "./i18n";

// The kinds of way, in the order they are offered, each with what it is.
const kinds: { type: string; label: string; about: Key }[] = [
  { type: "tls", label: "TLS", about: "wayTls" },
  { type: "reality", label: "Reality", about: "wayReality" },
  { type: "xhttp", label: "XHTTP", about: "wayXhttp" },
  { type: "quic", label: "QUIC", about: "wayQuic" },
  { type: "ssh", label: "SSH", about: "waySsh" },
  { type: "cdn", label: "CDN", about: "wayCdn" },
  { type: "dns", label: "DNS", about: "wayDns" },
];
export const label = (type: string) => kinds.find((k) => k.type === type)?.label ?? type.toUpperCase();

// checkOf is what the last try found of a way: the try of its kind on
// its port.
function checkOf(w: Way, checks: CheckView | null): WayCheck | undefined {
  if (!checks) return undefined;
  const same = checks.ways.filter((c) => c.kind === w.type);
  return same.find((c) => c.port === String(w.port)) ?? (same.length === 1 ? same[0] : undefined);
}

export function WaysTab(props: { serverId: string; address?: string; checks: CheckView | null; onChecks: (c: CheckView) => void; onChanged: () => void }) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [ways, setWays] = useState<Way[] | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState<Way | null>(null);
  const [sheet, setSheet] = useState<"" | "add" | "address" | "port" | "edit" | "remove">("");
  const [old, setOld] = useState(false);
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(0);
  const [checking, setChecking] = useState(false);

  const load = useCallback(async () => {
    try {
      setWays(await api.ways(props.serverId));
      setError("");
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        setOld(true); // a server before the ways were changed through its API
        return;
      }
      setError(errorText(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.serverId]);

  useEffect(() => {
    load();
  }, [load]);

  // done is said after a change: the list read again, the server's
  // figures too, and the note that the links changed.
  const done = () => {
    setChanged(true);
    setSheet("");
    setOpen(null);
    load();
    props.onChanged();
  };

  const toggle = async (w: Way) => {
    setBusy(w.n);
    setError("");
    try {
      await api.changeWay(props.serverId, w.n, { disabled: !w.disabled });
      done();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(0);
    }
  };

  const check = async () => {
    setChecking(true);
    setError("");
    try {
      props.onChecks(await api.checkWays(props.serverId));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setChecking(false);
    }
  };

  if (old) return <p className="note">{t("olderServer", { v: "v0.25.0" })}</p>;

  const at = props.checks ? new Date(props.checks.at) : null;
  return (
    <>
      <ul className="group">
        <li>
          <button className="item" onClick={() => setSheet("address")}>
            <span className="what">
              <span className="title">{t("addressRow")}</span>
              <span className="sub ltr">
                {props.address || t("noAddressShort")}
              </span>
            </span>
            <Chevron />
          </button>
        </li>
      </ul>

      <div className="section-head">
        <h2>{t("ways")}</h2>
        {at && <span className="small quiet">{t("checkedAt", { time: fmt.time(lang, at) })}</span>}
      </div>
      <ErrorLine text={error} />
      {changed && (
        <p className="note small" role="status">
          {t("waysChanged")}
        </p>
      )}
      {props.checks?.local && <p className="note small">{t("checkLocal")}</p>}
      {ways && ways.length === 0 && (
        <div className="empty">
          <p>{t("noWays")}</p>
        </div>
      )}
      {ways && ways.length > 0 && (
        <ul className="group">
          {ways.map((w) => (
            <li key={`${w.n}-${w.type}-${w.listen}`} className="item way-row" data-off={w.disabled || undefined}>
              <button
                className="what"
                onClick={() => {
                  setOpen(w);
                  setSheet("");
                }}
              >
                <span className="kind">
                  <strong>{label(w.type)}</strong>
                  <span className="small quiet">{w.type === "dns" ? <bdi dir="ltr">{w.zone}</bdi> : wayPort(w, t, lang)}</span>
                </span>
                <WayLine way={w} check={checkOf(w, props.checks)} checking={checking} />
              </button>
              <Switch checked={!w.disabled} onChange={() => toggle(w)} label={t("wayOn", { way: label(w.type) })} disabled={busy === w.n} />
            </li>
          ))}
        </ul>
      )}
      {checking && (
        <p className="waiting small" role="status">
          <span className="dot" aria-hidden="true" />
          {t("checkingLong")}
        </p>
      )}
      {ways && ways.length > 0 && (
        <button onClick={check} disabled={checking}>
          <Icon name="refresh" className={checking ? "spin" : undefined} />
          {props.checks ? t("checkAgain") : t("checkWays")}
        </button>
      )}
      <button className="dashed" onClick={() => setSheet("add")} disabled={!ways}>
        <Icon name="plus" />
        {t("addWay")}
      </button>
      <p className="help">{t("waysHelp")}</p>

      {open && !sheet && (
        <WaySheet
          way={open}
          check={checkOf(open, props.checks)}
          onClose={() => setOpen(null)}
          onPort={() => setSheet("port")}
          onEdit={() => setSheet("edit")}
          onRemove={() => setSheet("remove")}
        />
      )}
      {sheet === "add" && <AddWay serverId={props.serverId} onClose={() => setSheet("")} onAdded={done} />}
      {sheet === "port" && open && <MoveWay serverId={props.serverId} way={open} onClose={() => setSheet("")} onMoved={done} />}
      {sheet === "edit" && open && <EditWay serverId={props.serverId} way={open} onClose={() => setSheet("")} onChanged={done} />}
      {sheet === "remove" && open && (
        <Sheet title={`${label(open.type)}${t("comma")}${wayPort(open, t, lang)}`} onClose={() => setSheet("")}>
          <Confirm
            danger
            yes={t("remove")}
            text={t("removeWayConfirm", { way: label(open.type) })}
            onNo={() => setSheet("")}
            onYes={async () => {
              await api.removeWay(props.serverId, open.n);
              done();
            }}
          />
        </Sheet>
      )}
      {sheet === "address" && (
        <SetAddress
          serverId={props.serverId}
          address={props.address ?? ""}
          onClose={() => setSheet("")}
          onSet={(moved) => {
            setSheet("");
            if (moved) done();
            else props.onChanged();
          }}
        />
      )}
    </>
  );
}

function wayPort(w: Way, t: ReturnType<typeof useLang>["t"], lang: "fa" | "en"): string {
  const udp = w.type === "quic";
  const p = t("portN", { n: fmt.plain(lang, w.port) });
  return udp ? `${p} (UDP)` : p;
}

// WayLine is how a way stands, in a line: off, failed to start, what the
// last try found, or serving.
function WayLine({ way, check, checking }: { way: Way; check?: WayCheck; checking: boolean }) {
  const { lang, t } = useLang();
  if (way.disabled) return <span className="way-line quiet">{t("wayOffLine")}</span>;
  if (way.state === "failed")
    return (
      <span className="way-line bad-ink">
        <Icon name="close" />
        <span>
          {t("wayFailedLine")} <bdi dir="ltr">{way.error}</bdi>
        </span>
      </span>
    );
  if (check && !checking) {
    const ok = check.ok && check.out;
    return ok ? (
      <span className="way-line live-ink">
        <Icon name="check" />
        {t("checkWorks", { ms: fmt.number(lang, check.ms ?? 0) })}
      </span>
    ) : (
      <span className="way-line bad-ink">
        <Icon name="close" />
        <span>{why(t, check)}</span>
      </span>
    );
  }
  return <span className="way-line quiet">{t("serving")}</span>;
}

function WaySheet(props: { way: Way; check?: WayCheck; onClose: () => void; onPort: () => void; onEdit: () => void; onRemove: () => void }) {
  const { lang, t } = useLang();
  const w = props.way;
  return (
    <Sheet title={w.type === "dns" ? label(w.type) : `${label(w.type)}${t("comma")}${wayPort(w, t, lang)}`} onClose={props.onClose}>
      <WayLine way={w} check={props.check} checking={false} />
      <ul className="group">
        {(w.reach || w.zone || w.host) && (
          <li className="item">
            <span className="what">
              <span className="title">{t("wayReach")}</span>
            </span>
            <span className="value" dir="ltr">
              {w.reach || w.zone || w.host}
            </span>
          </li>
        )}
        {w.target && (
          <li className="item">
            <span className="what">
              <span className="title">{t("realSite")}</span>
            </span>
            <span className="value" dir="ltr">
              {w.target}
            </span>
          </li>
        )}
        <li className="item">
          <span className="what">
            <span className="title">{t("wayListens")}</span>
          </span>
          <span className="value" dir="ltr">
            {w.sockets.map((s) => s.replace(/^(tcp|udp) /, (_, n: string) => n.toUpperCase() + " ")).join(", ") || "—"}
          </span>
        </li>
      </ul>
      {behindCDN(w) && <CDNSteps way={w} />}
      <ul className="group">
        {w.type !== "dns" && (
          <li>
            <button className="item" onClick={props.onPort}>
              <span className="what">
                <span className="title">{t("changePort")}</span>
              </span>
              <span className="value">{fmt.plain(lang, w.port)}</span>
              <Chevron />
            </button>
          </li>
        )}
        <li>
          <button className="item" onClick={props.onEdit}>
            <span className="what">
              <span className="title">{t("waySettings")}</span>
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <button className="item danger-row" onClick={props.onRemove}>
            {t("removeWay")}
          </button>
        </li>
      </ul>
    </Sheet>
  );
}

function AddWay(props: { serverId: string; onClose: () => void; onAdded: (w: Way) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const typeId = useId();
  const [type, setType] = useState("tls");
  const [port, setPort] = useState("");
  const [target, setTarget] = useState("www.microsoft.com");
  const [host, setHost] = useState("");
  const [zone, setZone] = useState("");
  const [obfs, setObfs] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const about = kinds.find((k) => k.type === type)?.about;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    const w: NewWay = { type };
    const p = parseInt(port.replace(/[۰-۹]/g, (d) => String("۰۱۲۳۴۵۶۷۸۹".indexOf(d))), 10);
    if (port.trim() && type !== "dns") {
      if (!Number.isFinite(p) || p < 1 || p > 65535) {
        setError(t("badPort"));
        return;
      }
      w.port = p;
    }
    if (type === "reality") w.target = target.trim();
    if (type === "cdn" || type === "xhttp") w.host = host.trim() || undefined;
    if (type === "dns") w.zone = zone.trim();
    if (type === "quic" && obfs) w.obfs = true;
    setBusy(true);
    try {
      props.onAdded(await api.addWay(props.serverId, w));
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  const ready = (type !== "reality" || target.trim()) && (type !== "cdn" || host.trim()) && (type !== "dns" || zone.trim());
  return (
    <Sheet title={t("addWay")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <div className="field">
          <label htmlFor={typeId}>{t("wayKind")}</label>
          <select id={typeId} value={type} onChange={(e) => setType(e.target.value)} dir="ltr">
            {kinds.map((k) => (
              <option key={k.type} value={k.type}>
                {k.label}
              </option>
            ))}
          </select>
          {about && <p className="hint">{t(about)}</p>}
        </div>
        {type === "reality" && <Field label={t("realSite")} hint={t("realSiteHelp")} value={target} onChange={setTarget} dir="ltr" required />}
        {type === "cdn" && <Field label={t("cdnName")} hint={t("cdnNameHelp")} value={host} onChange={setHost} dir="ltr" required placeholder="cdn.example.com" />}
        {type === "xhttp" && (
          <Field label={`${t("cdnName")} (${t("optional")})`} hint={t("xhttpHostHelp")} value={host} onChange={setHost} dir="ltr" placeholder="cdn.example.com" />
        )}
        {type === "dns" && <Field label={t("zone")} hint={t("zoneHelp")} value={zone} onChange={setZone} dir="ltr" required placeholder="t.example.com" />}
        {type === "quic" && (
          <label className="check">
            <input type="checkbox" checked={obfs} onChange={(e) => setObfs(e.target.checked)} />
            <span>{t("quicObfs")}</span>
          </label>
        )}
        {type !== "dns" && (
          <Field
            label={`${t("port")} (${t("optional")})`}
            hint={t(type === "cdn" || (type === "xhttp" && host.trim()) ? "cdnPortHelp" : "wayPortHelp")}
            value={port}
            onChange={setPort}
            dir="ltr"
            inputMode="numeric"
          />
        )}
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !ready}>
            {busy ? t("adding") : t("add")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

function MoveWay(props: { serverId: string; way: Way; onClose: () => void; onMoved: (w: Way) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [port, setPort] = useState(String(props.way.port || ""));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const p = parseInt(port.replace(/[۰-۹]/g, (d) => String("۰۱۲۳۴۵۶۷۸۹".indexOf(d))), 10);
    if (!Number.isFinite(p) || p < 1 || p > 65535) {
      setError(t("badPort"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      props.onMoved(await api.changeWay(props.serverId, props.way.n, { port: p }));
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={`${label(props.way.type)} · ${t("port")}`} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("newPort")} hint={t(behindCDN(props.way) ? "cdnPortHelp" : "newPortHelp")} value={port} onChange={setPort} dir="ltr" inputMode="numeric" required />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !port.trim() || port === String(props.way.port)}>
            {t("save")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

function SetAddress(props: { serverId: string; address: string; onClose: () => void; onSet: (moved: boolean) => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [address, setAddress] = useState(props.address);
  const [ways, setWays] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.setAddress(props.serverId, address.trim(), ways);
      props.onSet(ways);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("serverAddress")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("serverAddress")} hint={t("serverAddressHelp")} value={address} onChange={setAddress} dir="ltr" required placeholder="vpn.example.org" />
        <label className="check">
          <input type="checkbox" checked={ways} onChange={(e) => setWays(e.target.checked)} />
          <span>{t("addressAllWays")}</span>
        </label>
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !address.trim() || (address.trim() === props.address && !ways)}>
            {t("save")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

// What each kind of way has that can be changed.
const settingsOf: Record<string, (keyof WayChange)[]> = {
  tls: ["address", "name", "decoy", "fingerprint"],
  reality: ["address", "target", "server_names", "fingerprint"],
  xhttp: ["address", "name", "host", "path", "mode"],
  cdn: ["host", "path", "decoy"],
  quic: ["address", "name", "ports"],
  ssh: ["address", "ssh_user", "banner"],
  dns: ["zone", "resolvers", "record"],
};
const lists: (keyof WayChange)[] = ["server_names", "resolvers"];
const formsOf = ["tls", "reality", "cdn", "xhttp"];
const allForms = ["whole", "pieces", "sni"];

function EditWay(props: { serverId: string; way: Way; onClose: () => void; onChanged: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const w = props.way;
  const fields = settingsOf[w.type] ?? [];
  const start = (k: keyof WayChange): string => {
    const v = (w as unknown as Record<string, unknown>)[k];
    return Array.isArray(v) ? v.join(", ") : typeof v === "string" ? v : "";
  };
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(fields.map((k) => [k, start(k)])));
  const [forms, setForms] = useState<string[]>(w.forms && w.forms.length > 0 ? w.forms : allForms);
  const [obfs, setObfs] = useState(!!w.obfs);
  const [stealth, setStealth] = useState(!!w.stealth);
  const [newSecret, setNewSecret] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const change: Record<string, unknown> = {};
    for (const k of fields) {
      if (values[k] === start(k)) continue;
      change[k] = lists.includes(k)
        ? values[k]
            .split(/[\s,،]+/)
            .map((x) => x.trim())
            .filter(Boolean)
        : values[k].trim();
    }
    if (formsOf.includes(w.type)) {
      const was = w.forms && w.forms.length > 0 ? w.forms : allForms;
      if (forms.join(",") !== was.join(",")) change.forms = forms.length === allForms.length ? [] : forms;
    }
    if (w.type === "quic" && obfs !== !!w.obfs) change.obfs = obfs;
    if (w.type === "dns" && stealth !== !!w.stealth) change.stealth = stealth;
    if (newSecret) change.new_secret = true;
    if (Object.keys(change).length === 0) {
      props.onClose();
      return;
    }
    setBusy(true);
    setError("");
    try {
      await api.changeWay(props.serverId, w.n, change as WayChange);
      props.onChanged();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  const labels: Record<string, string> = {
    address: t("wayAddress"),
    name: t("wayName"),
    host: t("cdnName"),
    path: t("wayPath"),
    mode: t("wayMode"),
    target: t("realSite"),
    server_names: t("wayServerNames"),
    decoy: t("wayDecoy"),
    fingerprint: t("wayFingerprint"),
    zone: t("zone"),
    resolvers: t("wayResolvers"),
    record: t("wayRecord"),
    ports: t("wayPorts"),
    ssh_user: t("waySshUser"),
    banner: t("wayBanner"),
  };
  const hints: Record<string, string> = {
    address: t("wayAddressHelp"),
    name: t("wayNameHelp"),
    fingerprint: "chrome, firefox, safari, edge, ios, android",
    mode: "packet-up, stream-up",
    record: "txt, aaaa, a",
    ports: "20000-20100",
  };
  return (
    <Sheet title={`${label(w.type)} · ${t("edit")}`} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        {fields.map((k) => (
          <Field
            key={k}
            label={labels[k] ?? k}
            hint={hints[k]}
            value={values[k] ?? ""}
            onChange={(v) => setValues((o) => ({ ...o, [k]: v }))}
            dir="ltr"
          />
        ))}
        {formsOf.includes(w.type) && (
          <fieldset className="choices">
            <legend>{t("wayForms")}</legend>
            {allForms.map((f) => (
              <label key={f} className="check">
                <input
                  type="checkbox"
                  checked={forms.includes(f)}
                  onChange={(e) => setForms((o) => (e.target.checked ? allForms.filter((x) => x === f || o.includes(x)) : o.filter((x) => x !== f)))}
                />
                <span>{t(f === "whole" ? "formWhole" : f === "pieces" ? "formPieces" : "formSni")}</span>
              </label>
            ))}
          </fieldset>
        )}
        {w.type === "quic" && (
          <label className="check">
            <input type="checkbox" checked={obfs} onChange={(e) => setObfs(e.target.checked)} />
            <span>{t("quicObfs")}</span>
          </label>
        )}
        {w.type === "dns" && (
          <label className="check">
            <input type="checkbox" checked={stealth} onChange={(e) => setStealth(e.target.checked)} />
            <span>{t("wayStealth")}</span>
          </label>
        )}
        {(w.type === "ssh" || (w.type === "quic" && w.obfs)) && (
          <label className="check">
            <input type="checkbox" checked={newSecret} onChange={(e) => setNewSecret(e.target.checked)} />
            <span>{t("wayNewSecret")}</span>
          </label>
        )}
        <p className="quiet small">{t("wayEditHelp")}</p>
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || (formsOf.includes(w.type) && forms.length === 0)}>
            {t("save")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

// A way a CDN reaches: clients come to the CDN on 443, and the CDN must
// come on to the port the way has, speaking what it speaks.
function behindCDN(w: Way): boolean {
  return w.type === "cdn" || (w.type === "xhttp" && !!w.host);
}

function CDNSteps(props: { way: Way }) {
  const { t } = useLang();
  const w = props.way;
  const tls = !!w.certificate;
  const usual = tls ? 443 : 80;
  return (
    <details className="note cdn-steps small">
      <summary>{t("cdnStepsTitle")}</summary>
      <ol>
        <li>{t("cdnStepDNS", { host: w.host ?? "" })}</li>
        <li>{t(tls ? "cdnStepFull" : "cdnStepFlexible", { host: w.host ?? "" })}</li>
        {w.port !== usual && <li>{t("cdnStepPort", { host: w.host ?? "", port: String(w.port) })}</li>}
        <li>{t("cdnStepOpen", { port: String(w.port) })}</li>
        <li>{t("cdnStepTry", { host: w.host ?? "" })}</li>
      </ol>
    </details>
  );
}
