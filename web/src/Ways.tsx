// SPDX-License-Identifier: AGPL-3.0-or-later
// A server's ways in: each with where it listens and how it fares; new
// ones, a port changed, one turned off or on, one taken away. The server
// takes each change at once, with no restart.

import { useCallback, useEffect, useId, useState, type FormEvent } from "react";
import { api, type NewWay, type Way } from "./api";
import { Confirm, ErrorLine, Field, Sheet, useErrorText, useLang } from "./ui";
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
const label = (type: string) => kinds.find((k) => k.type === type)?.label ?? type;

export function WaysSection(props: { serverId: string; address?: string; onChanged: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [ways, setWays] = useState<Way[] | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [moving, setMoving] = useState<Way | null>(null);
  const [removing, setRemoving] = useState<Way | null>(null);
  const [addressing, setAddressing] = useState(false);
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(0);

  const load = useCallback(async () => {
    try {
      setWays(await api.ways(props.serverId));
      setError("");
    } catch (e) {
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

  return (
    <section className="ways" aria-labelledby="ways-title">
      <div className="users-head">
        <h2 id="ways-title">{t("ways")}</h2>
        <button className={ways && ways.length === 0 ? "primary" : undefined} onClick={() => setAdding(true)} disabled={!ways}>
          {t("addWay")}
        </button>
      </div>
      <p className="quiet small">
        {props.address ? (
          <>
            {t("reachedAt")} <span dir="ltr">{props.address}</span>{" "}
          </>
        ) : (
          <>{t("noAddress")} </>
        )}
        <button className="link-button" onClick={() => setAddressing(true)}>
          {t("change")}
        </button>
      </p>
      <ErrorLine text={error} />
      {changed && (
        <p className="note" role="status">
          {t("waysChanged")}
        </p>
      )}
      {ways && ways.length === 0 && <p className="empty-ways">{t("noWays")}</p>}
      {ways && ways.length > 0 && (
        <ul className="plain-list way-list">
          {ways.map((w) => (
            <li key={`${w.n}-${w.type}-${w.listen}`} className="item way" data-state={w.disabled ? "off" : w.state}>
              <div className="way-what">
                <div className="way-top">
                  <strong>{label(w.type)}</strong>
                  <WayState way={w} />
                </div>
                <p className="small">
                  <bdi dir="ltr">
                    {w.reach || w.zone || w.host}
                    {w.target && <span className="quiet"> · {w.target}</span>}
                  </bdi>
                </p>
                <p className="quiet small">
                  <bdi dir="ltr">{w.sockets.map((s) => s.replace(/^(tcp|udp) /, (_, n: string) => n.toUpperCase() + " ")).join(", ")}</bdi>
                </p>
                {w.state === "failed" && !w.disabled && w.error && (
                  <p className="way-error small">
                    <bdi dir="ltr">{w.error}</bdi>
                  </p>
                )}
              </div>
              <div className="row tight way-actions">
                {w.type !== "dns" && (
                  <button className="ghost" onClick={() => setMoving(w)} disabled={busy === w.n}>
                    {t("port")}
                  </button>
                )}
                <button className="ghost" onClick={() => toggle(w)} disabled={busy === w.n}>
                  {w.disabled ? t("turnOn") : t("turnOff")}
                </button>
                <button className="ghost" onClick={() => setRemoving(w)} disabled={busy === w.n}>
                  {t("remove")}
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}

      {adding && (
        <AddWay
          serverId={props.serverId}
          onClose={() => setAdding(false)}
          onAdded={() => {
            setAdding(false);
            done();
          }}
        />
      )}
      {moving && (
        <MoveWay
          serverId={props.serverId}
          way={moving}
          onClose={() => setMoving(null)}
          onMoved={() => {
            setMoving(null);
            done();
          }}
        />
      )}
      {removing && (
        <Sheet title={`${label(removing.type)} · ${removing.port || removing.zone}`} onClose={() => setRemoving(null)}>
          <Confirm
            danger
            text={t("removeWayConfirm", { way: label(removing.type) })}
            onNo={() => setRemoving(null)}
            onYes={async () => {
              try {
                await api.removeWay(props.serverId, removing.n);
                setRemoving(null);
                done();
              } catch (e) {
                setRemoving(null);
                setError(errorText(e));
              }
            }}
          />
        </Sheet>
      )}
      {addressing && (
        <SetAddress
          serverId={props.serverId}
          address={props.address ?? ""}
          onClose={() => setAddressing(false)}
          onSet={() => {
            setAddressing(false);
            props.onChanged();
          }}
        />
      )}
    </section>
  );
}

function WayState({ way }: { way: Way }) {
  const { t } = useLang();
  if (way.disabled) {
    return (
      <span className="state" data-state="disabled">
        {t("disabled")}
      </span>
    );
  }
  if (way.state === "failed") {
    return (
      <span className="state" data-state="expired">
        {t("wayFailed")}
      </span>
    );
  }
  if (way.state === "serving") return <span className="state">{t("serving")}</span>;
  return null;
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
          <Field label={`${t("port")} (${t("optional")})`} hint={t("wayPortHelp")} value={port} onChange={setPort} dir="ltr" inputMode="numeric" />
        )}
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !ready}>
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
        <Field label={t("newPort")} hint={t("newPortHelp")} value={port} onChange={setPort} dir="ltr" inputMode="numeric" required />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !port.trim() || port === String(props.way.port)}>
            {t("save")}
          </button>
          <button type="button" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

function SetAddress(props: { serverId: string; address: string; onClose: () => void; onSet: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [address, setAddress] = useState(props.address);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.setAddress(props.serverId, address.trim());
      props.onSet();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("serverAddress")} onClose={props.onClose}>
      <form onSubmit={submit} className="form">
        <Field label={t("serverAddress")} hint={t("serverAddressHelp")} value={address} onChange={setAddress} dir="ltr" required placeholder="203.0.113.5" />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !address.trim() || address.trim() === props.address}>
            {t("save")}
          </button>
          <button type="button" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
