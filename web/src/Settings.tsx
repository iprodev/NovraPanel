// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from "react";
import { api, type Me } from "./api";
import type { Lang } from "./i18n";
import { ErrorLine, Field, useErrorText, useLang } from "./ui";
import { BackupCard, UpdatesCard } from "./Upkeep";

export function Settings(props: { me: Me; lang: Lang; onLang: (l: Lang) => void; onSignedOut: () => void }) {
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
    setDone(false);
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
    <section className="screen narrow">
      <div className="screen-head">
        <h1>{t("settings")}</h1>
      </div>

      <div className="setting">
        <h2>{t("language")}</h2>
        <div className="lang-switch" role="group" aria-label={t("language")}>
          <button type="button" aria-pressed={props.lang === "fa"} onClick={() => props.onLang("fa")}>
            فارسی
          </button>
          <button type="button" aria-pressed={props.lang === "en"} onClick={() => props.onLang("en")}>
            English
          </button>
        </div>
      </div>

      <UpdatesCard />

      <BackupCard />

      <form className="setting form" onSubmit={submit}>
        <h2>{t("changePassword")}</h2>
        <input type="text" name="username" autoComplete="username" value={props.me.name} readOnly hidden />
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
        </div>
      </form>

      <div className="setting">
        <p className="quiet small" dir="ltr">
          {t("panelVersion", { v: props.me.version || "dev" })} · {props.me.name}
        </p>
        <button
          onClick={async () => {
            await api.logout().catch(() => {});
            props.onSignedOut();
          }}
        >
          {t("signOut")}
        </button>
      </div>
    </section>
  );
}
