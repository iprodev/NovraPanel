// SPDX-License-Identifier: AGPL-3.0-or-later
// What the screens are made of.

import { createContext, useContext, useEffect, useId, useRef, useState, type ReactNode } from "react";
import QRCode from "qrcode";
import { ApiError } from "./api";
import { translate, type Key, type Lang } from "./i18n";
import * as fmt from "./format";

export const LangContext = createContext<Lang>("fa");

export function useLang() {
  const lang = useContext(LangContext);
  const t = (key: Key, vars?: Record<string, string | number>) => translate(lang, key, vars);
  return { lang, t };
}

// errorText is what is said of a failure: the panel's own words where it
// has them, the server's after them.
export function useErrorText() {
  const { t } = useLang();
  return (e: unknown): string => {
    if (e instanceof ApiError) {
      if (e.status === 0) return t("unreachablePanel");
      if (e.status === 429) return t("tooMany", { n: e.wait || 30 });
      if (e.fromServer && e.status === 502) return `${t("unreachable")} ${e.message}`;
      if (e.fromServer) return t("serverSaid", { msg: e.message });
      return e.message;
    }
    return t("error");
  };
}

// Sheet is a panel over the screen: from the bottom on a phone, at the
// side on a wide screen. Escape and the backdrop close it.
export function Sheet(props: { title: string; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const { t } = useLang();
  const ref = useRef<HTMLDivElement>(null);
  const titleId = useId();
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    // A form's first field; a sheet that shows something, itself, from
    // its top (a link to copy is not where it starts).
    const first = ref.current?.querySelector<HTMLElement>("form input:not([readonly]), form textarea:not([readonly]), form select") ?? ref.current;
    first?.focus({ preventScroll: first === ref.current });
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") props.onClose();
    };
    document.addEventListener("keydown", onKey);
    document.body.classList.add("sheet-open");
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.classList.remove("sheet-open");
      before?.focus();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return (
    <div className="backdrop" onMouseDown={(e) => e.target === e.currentTarget && props.onClose()}>
      <div className={props.wide ? "sheet wide" : "sheet"} role="dialog" aria-modal="true" aria-labelledby={titleId} ref={ref} tabIndex={-1}>
        <header className="sheet-head">
          <h2 id={titleId}>{props.title}</h2>
          <button className="icon" onClick={props.onClose} aria-label={t("close")}>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </button>
        </header>
        <div className="sheet-body">{props.children}</div>
      </div>
    </div>
  );
}

export function Field(props: {
  label: string;
  hint?: string;
  value: string;
  onChange: (v: string) => void;
  type?: string;
  placeholder?: string;
  dir?: "ltr" | "rtl" | "auto";
  autoComplete?: string;
  inputMode?: "text" | "numeric" | "decimal";
  multiline?: boolean;
  required?: boolean;
}) {
  const id = useId();
  const common = {
    id,
    value: props.value,
    placeholder: props.placeholder,
    dir: props.dir ?? "auto",
    autoComplete: props.autoComplete ?? "off",
    required: props.required,
    "aria-describedby": props.hint ? id + "-hint" : undefined,
  };
  return (
    <div className="field">
      <label htmlFor={id}>{props.label}</label>
      {props.multiline ? (
        <textarea {...common} rows={3} onChange={(e) => props.onChange(e.target.value)} spellCheck={false} />
      ) : (
        <input
          {...common}
          type={props.type ?? "text"}
          inputMode={props.inputMode}
          spellCheck={false}
          autoCapitalize="off"
          onChange={(e) => props.onChange(e.target.value)}
        />
      )}
      {props.hint && (
        <p className="hint" id={id + "-hint"}>
          {props.hint}
        </p>
      )}
    </div>
  );
}

export function ErrorLine({ text }: { text: string }) {
  if (!text) return null;
  return (
    <p className="error-line" role="alert">
      {text}
    </p>
  );
}

// Meter is how much of a quota is used: a row of tiles, the colour of how
// close it is to the end. Without a quota the row is quiet.
export function Meter({ used, quota, state }: { used: number; quota: number; state: string }) {
  const share = quota > 0 ? Math.min(1, used / quota) : 0;
  let level = "ok";
  if (state === "used up" || state === "expired" || share >= 1) level = "over";
  else if (state === "disabled") level = "off";
  else if (share >= 0.8) level = "near";
  return (
    <div className={`meter ${quota > 0 ? "" : "unlimited"}`} data-level={level} aria-hidden="true">
      <span style={{ inlineSize: `${(share * 100).toFixed(1)}%` }} />
    </div>
  );
}

export function StateWord({ state }: { state: string }) {
  const { t } = useLang();
  const word: Record<string, Key> = { active: "active", expired: "expired", "used up": "usedUp", disabled: "disabled" };
  return (
    <span className="state" data-state={state}>
      {word[state] ? t(word[state]) : state}
    </span>
  );
}

// Ends says when a user's time ends.
export function Ends({ at, state }: { at?: string; state: string }) {
  const { lang, t } = useLang();
  if (!at) return <>{t("noEnd")}</>;
  const left = fmt.daysLeft(at);
  if (left < 0 || state === "expired") return <>{t("endedOn", { date: fmt.date(lang, at) })}</>;
  if (left <= 1) return <span className="soon">{t("oneDayLeft")}</span>;
  return <span className={left <= 3 ? "soon" : undefined}>{t("daysLeft", { n: fmt.number(lang, left) })}</span>;
}

export function Qr({ text }: { text: string }) {
  const { t } = useLang();
  const [src, setSrc] = useState("");
  useEffect(() => {
    let live = true;
    QRCode.toDataURL(text, { margin: 2, width: 560, errorCorrectionLevel: "M", color: { dark: "#0E1433", light: "#FFFFFF" } })
      .then((url) => live && setSrc(url))
      .catch(() => live && setSrc(""));
    return () => {
      live = false;
    };
  }, [text]);
  if (!src) return <div className="qr empty" />;
  return (
    <figure className="qr">
      <img src={src} alt={t("qrHelp")} width={280} height={280} />
      <figcaption>{t("qrHelp")}</figcaption>
    </figure>
  );
}

// LinkBox shows a link, with a button that copies it and, where the
// phone can, one that shares it.
export function LinkBox({ link }: { link: string }) {
  const { t } = useLang();
  const [copied, setCopied] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link);
    } catch {
      input.current?.select();
      document.execCommand?.("copy");
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };
  const share = typeof navigator.share === "function";
  return (
    <div className="linkbox">
      <input ref={input} readOnly value={link} dir="ltr" onFocus={(e) => e.target.select()} aria-label={t("link")} />
      <div className="row">
        <button className="primary" onClick={copy}>
          {copied ? t("copied") : t("copy")}
        </button>
        {share && (
          <button onClick={() => navigator.share({ text: link }).catch(() => {})}>{t("share")}</button>
        )}
      </div>
    </div>
  );
}

export function Confirm(props: { text: string; danger?: boolean; onYes: () => Promise<void> | void; onNo: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <div className="confirm" role="alertdialog" aria-live="assertive">
      <p>{props.text}</p>
      <ErrorLine text={error} />
      <div className="row">
        <button
          className={props.danger ? "danger" : "primary"}
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            setError("");
            try {
              await props.onYes();
            } catch (e) {
              setError(errorText(e));
              setBusy(false);
            }
          }}
        >
          {t("confirm")}
        </button>
        <button onClick={props.onNo} disabled={busy}>
          {t("cancel")}
        </button>
      </div>
    </div>
  );
}

// Logo is the Novra app's own icon: a way with a stop at each end, from
// the device, below, to the internet, above; also the letter N.
export function Logo({ className }: { className?: string }) {
  return (
    <svg className={className ?? "logo"} viewBox="4 4 100 100" aria-hidden="true">
      <rect x="4" y="4" width="100" height="100" rx="24" fill="#1E2F7A" />
      <path d="M40,71 L40,38 L68,70 L68,37" fill="none" stroke="#FFFFFF" strokeWidth="6" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="40" cy="71" r="6" fill="#FFFFFF" />
      <circle cx="68" cy="37" r="7.5" fill="#FFFFFF" />
      <circle cx="68" cy="37" r="5" fill="#12A5A0" />
    </svg>
  );
}
