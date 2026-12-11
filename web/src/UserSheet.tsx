// SPDX-License-Identifier: AGPL-3.0-or-later
// One user: their link and its code, what they used, and what can be done
// to them.

import { useEffect, useState, type FormEvent } from "react";
import { api, type User, type UserChange } from "./api";
import * as fmt from "./format";
import { Confirm, Ends, ErrorLine, Field, LinkBox, Meter, Qr, Sheet, StateWord, useErrorText, useLang } from "./ui";
import { OnlineList } from "./Customers";

type Asking = null | "quota" | "end" | "devices" | "note" | "reset" | "newKey" | "remove";

export function UserSheet(props: {
  serverId: string;
  user: User;
  onClose: () => void;
  onChanged: (u: User) => void;
  onRemoved: (name: string) => void;
}) {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [user, setUser] = useState(props.user);
  const [asking, setAsking] = useState<Asking>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  // The list may not carry the link: the user is asked for whole.
  useEffect(() => {
    api.user(props.serverId, props.user.name).then(
      (u) => setUser(u),
      (e) => setError(errorText(e)),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.serverId, props.user.name]);

  const change = async (c: UserChange) => {
    setBusy(true);
    setError("");
    try {
      const u = await api.changeUser(props.serverId, user.name, c);
      setUser(u);
      props.onChanged(u);
      setAsking(null);
    } catch (e) {
      setError(errorText(e));
      throw e;
    } finally {
      setBusy(false);
    }
  };
  const quietly = (c: UserChange) => change(c).catch(() => {});

  return (
    <Sheet title={user.name} onClose={props.onClose} wide>
      <div className="user-sheet">
        <div className="user-summary">
          <div className="user-top">
            <StateWord state={user.state} />
            <span className="quiet">
              <Ends at={user.expires_at} state={user.state} />
            </span>
          </div>
          <Meter used={user.used} quota={user.quota} state={user.state} />
          <p className="user-bottom">
            <span>
              {user.quota > 0
                ? t("usedOf", { used: fmt.bytes(lang, user.used), quota: fmt.bytes(lang, user.quota) })
                : t("usedNoLimit", { used: fmt.bytes(lang, user.used) })}
            </span>
            <span className="quiet">
              {t("down")} {fmt.bytes(lang, user.down)} · {t("up")} {fmt.bytes(lang, user.up)}
            </span>
          </p>
          {user.note && <p className="note">{user.note}</p>}
        </div>

        {user.online !== undefined && (
          <section className="routing-part">
            <div className="part-head">
              <h3>
                {user.devices
                  ? t("devicesOf", { n: fmt.number(lang, user.online.length), of: fmt.number(lang, user.devices) })
                  : t("devicesOn", { n: fmt.number(lang, user.online.length) })}
              </h3>
            </div>
            <OnlineList online={user.online} />
          </section>
        )}

        {user.link && (
          <div className="user-link">
            <Qr text={user.link} />
            <LinkBox link={user.link} />
          </div>
        )}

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
          <button disabled={busy} onClick={() => setAsking("note")}>
            {t("setNote")}
          </button>
          <button disabled={busy} onClick={() => quietly({ disabled: !user.disabled })}>
            {user.disabled ? t("turnOn") : t("turnOff")}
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
            start={user.quota > 0 ? String(user.quota / 1e9) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => change({ quota: fmt.quotaInput(v) || "0" })}
          />
        )}
        {asking === "end" && (
          <OneField
            label={t("endDate")}
            hint={t("endDateHelp")}
            type="date"
            start={user.expires_at ? user.expires_at.slice(0, 10) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => change({ expires: v.trim() })}
          />
        )}
        {asking === "devices" && (
          <OneField
            label={t("devices")}
            hint={t("devicesHelp")}
            start={user.devices ? String(user.devices) : ""}
            onCancel={() => setAsking(null)}
            onSave={(v) => {
              const n = parseInt(fmt.digitsInput(v), 10);
              return change({ devices: Number.isFinite(n) && n > 0 ? n : 0 });
            }}
          />
        )}
        {asking === "note" && <OneField label={t("note")} start={user.note ?? ""} onCancel={() => setAsking(null)} onSave={(v) => change({ note: v.trim() })} />}
        {asking === "reset" && (
          <Confirm text={t("resetConfirm", { name: user.name })} onNo={() => setAsking(null)} onYes={() => change({ reset: true })} />
        )}
        {asking === "newKey" && (
          <Confirm text={t("newKeyConfirm", { name: user.name })} onNo={() => setAsking(null)} onYes={() => change({ new_key: true })} />
        )}
        {asking === "remove" && (
          <Confirm
            danger
            text={t("removeUserConfirm", { name: user.name })}
            onNo={() => setAsking(null)}
            onYes={async () => {
              await api.removeUser(props.serverId, user.name);
              props.onRemoved(user.name);
            }}
          />
        )}
      </div>
    </Sheet>
  );
}

export function OneField(props: { label: string; hint?: string; start: string; type?: string; onSave: (v: string) => Promise<void>; onCancel: () => void }) {
  const { t } = useLang();
  const [v, setV] = useState(props.start);
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      await props.onSave(v);
    } catch {
      setBusy(false);
    }
  };
  return (
    <form className="form inline-form" onSubmit={submit}>
      <Field label={props.label} hint={props.hint} value={v} onChange={setV} type={props.type} dir="ltr" />
      <div className="row">
        <button className="primary" type="submit" disabled={busy}>
          {busy ? t("saving") : t("save")}
        </button>
        <button type="button" onClick={props.onCancel} disabled={busy}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
