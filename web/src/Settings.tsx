// SPDX-License-Identifier: AGPL-3.0-or-later
// The settings, in groups: language and look; the plans new customers
// start with; bringing everything up to date; the backup; signing in.

import { useEffect, useId, useState, type FormEvent } from "react";
import { api, type Me, type Plan } from "./api";
import type { Theme } from "./App";
import { planLabel } from "./Customers";
import * as fmt from "./format";
import type { Lang } from "./i18n";
import { BackupGroup, UpdatesGroup } from "./Upkeep";
import { Chevron, Confirm, ErrorLine, Field, Head, Icon, Sheet, Stepper, useErrorText, useLang } from "./ui";

export function Settings(props: { me: Me; lang: Lang; onLang: (l: Lang) => void; theme: Theme; onTheme: (t: Theme) => void; onSignedOut: () => void }) {
  const { t } = useLang();
  const [sheet, setSheet] = useState<"" | "lang" | "theme" | "password">("");
  const themes: [Theme, string][] = [
    ["system", t("themeSystem")],
    ["light", t("themeLight")],
    ["dark", t("themeDark")],
  ];
  return (
    <section className="screen">
      <Head title={t("settings")} />
      <ul className="group">
        <li>
          <button className="item" onClick={() => setSheet("lang")}>
            <span className="what">
              <span className="title">{t("language")}</span>
            </span>
            <span className="value">{props.lang === "fa" ? "فارسی" : "English"}</span>
            <Chevron />
          </button>
        </li>
        <li>
          <button className="item" onClick={() => setSheet("theme")}>
            <span className="what">
              <span className="title">{t("look")}</span>
            </span>
            <span className="value">{themes.find(([k]) => k === props.theme)?.[1]}</span>
            <Chevron />
          </button>
        </li>
      </ul>

      {props.me.role !== "reseller" && (
        <>
          <PlansGroup />
          <UpdatesGroup />
          <BackupGroup />
        </>
      )}

      <h2 className="group-heading">{t("signInGroup")}</h2>
      <ul className="group">
        <li>
          <button className="item" onClick={() => setSheet("password")}>
            <span className="what">
              <span className="title">{t("changePassword")}</span>
            </span>
            <span className="value" dir="ltr">
              {props.me.name}
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <button
            className="item danger-row"
            onClick={async () => {
              await api.logout().catch(() => {});
              props.onSignedOut();
            }}
          >
            {t("signOut")}
          </button>
        </li>
      </ul>
      <p className="help" dir="ltr" style={{ textAlign: "center" }}>
        NovraPanel {props.me.version || "dev"}
      </p>

      {sheet === "lang" && (
        <Sheet title={t("language")} onClose={() => setSheet("")}>
          <Pick
            legend={t("language")}
            value={props.lang}
            options={[
              ["fa", "فارسی"],
              ["en", "English"],
            ]}
            onChange={(v) => {
              props.onLang(v as Lang);
              setSheet("");
            }}
          />
        </Sheet>
      )}
      {sheet === "theme" && (
        <Sheet title={t("look")} onClose={() => setSheet("")}>
          <Pick
            legend={t("look")}
            value={props.theme}
            options={themes}
            onChange={(v) => {
              props.onTheme(v as Theme);
              setSheet("");
            }}
          />
        </Sheet>
      )}
      {sheet === "password" && <PasswordSheet me={props.me} onClose={() => setSheet("")} />}
    </section>
  );
}

function Pick(props: { legend: string; value: string; options: [string, string][]; onChange: (v: string) => void }) {
  const name = useId();
  return (
    <fieldset className="choices">
      <legend className="visually-hidden">{props.legend}</legend>
      <div className="group">
        {props.options.map(([k, word]) => (
          <label key={k} className="item check">
            <input type="radio" name={name} checked={props.value === k} onChange={() => props.onChange(k)} />
            <span>{word}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}

function PlansGroup() {
  const { lang, t } = useLang();
  const errorText = useErrorText();
  const [plans, setPlans] = useState<Plan[] | null>(null);
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.plans().then(setPlans, (e) => setError(errorText(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const save = async (list: Plan[]) => {
    setPlans(await api.setPlans(list));
    setEditing(null);
  };
  return (
    <>
      <h2 className="group-heading">{t("plans")}</h2>
      {plans && plans.length > 0 && (
        <ul className="group">
          {plans.map((p, i) => (
            <li key={i}>
              <button className="item" onClick={() => setEditing(i)}>
                <span className="what">
                  <span className="title">{planLabel(p, t, lang)}</span>
                  <span className="sub">{p.devices ? t("devicesN", { n: fmt.number(lang, p.devices) }) : t("anyNumberDevices")}</span>
                </span>
                <Chevron />
              </button>
            </li>
          ))}
        </ul>
      )}
      <ErrorLine text={error} />
      {plans && plans.length < 8 && (
        <button className="dashed" onClick={() => setEditing("new")}>
          <Icon name="plus" />
          {t("addPlan")}
        </button>
      )}
      <p className="help">{t("plansHelp")}</p>
      {editing !== null && plans && (
        <PlanSheet
          plan={editing === "new" ? undefined : plans[editing]}
          onClose={() => setEditing(null)}
          onSave={(p) => save(editing === "new" ? [...plans, p] : plans.map((x, i) => (i === editing ? p : x)))}
          onRemove={editing === "new" ? undefined : () => save(plans.filter((_, i) => i !== editing))}
        />
      )}
    </>
  );
}

function PlanSheet(props: { plan?: Plan; onClose: () => void; onSave: (p: Plan) => Promise<void>; onRemove?: () => Promise<void> }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const p = props.plan;
  const [gb, setGb] = useState<number | null>(p ? (p.quota > 0 ? p.quota / 1e9 : null) : 50);
  const [days, setDays] = useState<number | null>(p ? p.days || null : 30);
  const [devices, setDevices] = useState<number | null>(p ? p.devices || null : 2);
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await props.onSave({ quota: gb ? Math.round(gb * 1e9) : 0, days: days ?? 0, devices: devices ?? 0 });
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };
  return (
    <Sheet title={p ? t("editPlan") : t("addPlan")} onClose={props.onClose}>
      <form className="form" onSubmit={submit}>
        <ul className="group">
          <li className="item">
            <span className="what">
              <span className="title">{t("quota")}</span>
            </span>
            <Stepper label={t("quotaGb")} value={gb} onChange={(v) => setGb(v === 0 ? null : v)} unit={t("gb")} empty={t("unlimited")} more={t("oneGbMore")} less={t("oneGbLess")} fromEmpty={50} decimals={2} />
          </li>
          <li className="item">
            <span className="what">
              <span className="title">{t("days")}</span>
            </span>
            <Stepper label={t("days")} value={days} onChange={(v) => setDays(v === 0 ? null : v)} unit={t("dayUnit")} empty={t("noEnd")} more={t("oneDayMore")} less={t("oneDayLess")} fromEmpty={30} max={3650} />
          </li>
          <li className="item">
            <span className="what">
              <span className="title">{t("devicesTogether")}</span>
            </span>
            <Stepper
              label={t("devicesTogether")}
              value={devices}
              onChange={(v) => setDevices(v === 0 ? null : v)}
              unit={t("deviceUnit")}
              empty={t("anyNumber")}
              more={t("oneDeviceMore")}
              less={t("oneDeviceLess")}
              fromEmpty={1}
              max={100}
            />
          </li>
        </ul>
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit" disabled={busy}>
            {busy ? t("saving") : p ? t("save") : t("add")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
          {props.onRemove && (
            <button type="button" className="danger" onClick={() => setRemoving(true)}>
              {t("removePlan")}
            </button>
          )}
        </div>
        {removing && props.onRemove && <Confirm danger yes={t("remove")} text={t("removePlanConfirm")} onNo={() => setRemoving(false)} onYes={props.onRemove} />}
      </form>
    </Sheet>
  );
}

function PasswordSheet({ me, onClose }: { me: Me; onClose: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [old, setOld] = useState("");
  const [next, setNext] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.password(old, next);
      setOld("");
      setNext("");
      setDone(true);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("changePassword")} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <input type="text" name="username" autoComplete="username" value={me.name} readOnly hidden />
        <Field label={t("oldPassword")} type="password" value={old} onChange={setOld} autoComplete="current-password" dir="ltr" required />
        <Field label={t("newPassword")} hint={t("passwordHelp")} type="password" value={next} onChange={setNext} autoComplete="new-password" dir="ltr" required />
        <ErrorLine text={error} />
        {done && (
          <p className="ok-line" role="status">
            {t("passwordChanged")}
          </p>
        )}
        <div className="row">
          <button className="primary" type="submit" disabled={busy || !old || next.length < 10}>
            {busy ? t("saving") : t("save")}
          </button>
          <button type="button" className="ghost" onClick={onClose}>
            {done ? t("close") : t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
