// SPDX-License-Identifier: AGPL-3.0-or-later
import { useState, type FormEvent } from "react";
import { api, type Me } from "./api";
import { translate, type Lang } from "./i18n";
import { ApiError } from "./api";
import { ErrorLine, Field } from "./ui";

export function Login(props: { onSignedIn: (m: Me) => void; lang: Lang; onLang: (l: Lang) => void }) {
  const t = (k: Parameters<typeof translate>[1], v?: Record<string, string | number>) => translate(props.lang, k, v);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      props.onSignedIn(await api.login(name.trim(), password));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) setError(t("wrongPassword"));
      else if (err instanceof ApiError && err.status === 429) setError(t("tooMany", { n: err.wait || 30 }));
      else if (err instanceof ApiError && err.status === 0) setError(t("unreachablePanel"));
      else setError(err instanceof Error ? err.message : t("error"));
      setBusy(false);
    }
  };

  return (
    <div className="login">
      <div className="login-art" aria-hidden="true">
        <svg viewBox="0 0 120 120">
          <path d="M60 8l13 34 34 13-34 13-13 34-13-34-34-13 34-13z" />
          <path className="inner" d="M60 36l6 18 18 6-18 6-6 18-6-18-18-6 18-6z" />
        </svg>
      </div>
      <form className="login-form" onSubmit={submit}>
        <h1>NovraPanel</h1>
        <Field label={t("name")} value={name} onChange={setName} autoComplete="username" dir="ltr" required />
        <Field label={t("password")} value={password} onChange={setPassword} type="password" autoComplete="current-password" dir="ltr" required />
        <ErrorLine text={error} />
        <button className="primary wide" type="submit" disabled={busy || !name || !password}>
          {busy ? t("signingIn") : t("signIn")}
        </button>
        <div className="lang-switch" role="group" aria-label={t("language")}>
          <button type="button" aria-pressed={props.lang === "fa"} onClick={() => props.onLang("fa")}>
            فارسی
          </button>
          <button type="button" aria-pressed={props.lang === "en"} onClick={() => props.onLang("en")}>
            English
          </button>
        </div>
      </form>
    </div>
  );
}
