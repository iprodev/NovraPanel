// SPDX-License-Identifier: AGPL-3.0-or-later
// What the screens are made of: the app's pieces, on the web.

import { createContext, useContext, useEffect, useId, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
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

// useWide is whether the screen is as wide as query says: a computer's.
export function useWide(query = "(min-width: 1100px)"): boolean {
  return useSyncExternalStore(
    (on) => {
      const m = matchMedia(query);
      m.addEventListener("change", on);
      return () => m.removeEventListener("change", on);
    },
    () => matchMedia(query).matches,
  );
}

const paths: Record<string, ReactNode> = {
  back: <path d="m9 6 6 6-6 6" />,
  chev: <path d="m15 6-6 6 6 6" />,
  plus: <path d="M12 5v14M5 12h14" />,
  minus: <path d="M5 12h14" />,
  close: <path d="M6 6l12 12M18 6 6 18" />,
  check: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  search: (
    <>
      <circle cx="11" cy="11" r="6.5" />
      <path d="m20 20-4.2-4.2" />
    </>
  ),
  copy: (
    <>
      <rect x="8" y="8" width="12" height="12" rx="2" />
      <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" />
    </>
  ),
  page: <path d="M14 5h5v5M19 5l-8 8M18 14v4a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h4" />,
  refresh: <path d="M20 12a8 8 0 1 1-2.3-5.6M20 4v4h-4" />,
  up: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 16V8M8.5 11.5 12 8l3.5 3.5" />
    </>
  ),
  people: (
    <>
      <circle cx="9" cy="8" r="3.2" />
      <path d="M3.5 19c.8-3.2 3-5 5.5-5s4.7 1.8 5.5 5" />
      <path d="M15.5 5.2a3 3 0 0 1 0 5.6M17.5 14.4c1.5.7 2.6 2.4 3 4.6" />
    </>
  ),
  servers: (
    <>
      <rect x="4" y="4" width="16" height="7" rx="2" />
      <rect x="4" y="13" width="16" height="7" rx="2" />
      <path d="M8 7.5h.01M8 16.5h.01" />
    </>
  ),
  settings: (
    <>
      <path d="M4 7h10M18 7h2M4 17h4M12 17h8" />
      <circle cx="16" cy="7" r="2" />
      <circle cx="10" cy="17" r="2" />
    </>
  ),
  help: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .8-1 1.4v.3M12 17h.01" />
    </>
  ),
  share: <path d="M12 15V4M8 8l4-4 4 4M5 12v7a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-7" />,
  resellers: (
    <>
      <path d="M4 9.5 5.5 5h13L20 9.5" />
      <path d="M4 9.5c0 1.4 1.1 2.5 2.7 2.5s2.6-1.1 2.6-2.5c0 1.4 1.1 2.5 2.7 2.5s2.7-1.1 2.7-2.5c0 1.4 1 2.5 2.6 2.5S20 10.9 20 9.5" />
      <path d="M5.5 12v7h13v-7M10 19v-4h4v4" />
    </>
  ),
  chart: <path d="M5 19V11M10 19V6M15 19v-9M20 19V4" />,
};

export function Icon({ name, className }: { name: keyof typeof paths; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      {paths[name]}
    </svg>
  );
}

export function MoreIcon() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" style={{ fill: "currentColor", stroke: "none" }}>
      <circle cx="12" cy="5" r="1.8" />
      <circle cx="12" cy="12" r="1.8" />
      <circle cx="12" cy="19" r="1.8" />
    </svg>
  );
}

// Head is a screen's top: a way back (on screens below another), its
// name, and what can be done there.
export function Head(props: { title: ReactNode; back?: string; children?: ReactNode; titleDir?: "ltr" | "auto"; sub?: boolean }) {
  const { t } = useLang();
  return (
    <header className={props.back || props.sub ? "head sub" : "head"}>
      {props.back && (
        <a className="button icon" href={props.back} aria-label={t("back")}>
          <Icon name="back" />
        </a>
      )}
      <h1>{props.titleDir ? <bdi dir={props.titleDir}>{props.title}</bdi> : props.title}</h1>
      {props.children && <div className="actions">{props.children}</div>}
    </header>
  );
}

export function Tag({ kind, children }: { kind?: "live" | "ok" | "warn" | "bad" | "off"; children: ReactNode }) {
  return <span className={kind ? `tag ${kind}` : "tag"}>{children}</span>;
}

// Bar is how much of something is used.
export function Bar({ share, level }: { share: number; level?: "warn" | "bad" | "off" }) {
  return (
    <span className="bar" data-level={level} aria-hidden="true">
      <span style={{ inlineSize: `${Math.max(0, Math.min(1, share)) * 100}%` }} />
    </span>
  );
}

// Chevron is the sign that a row leads on.
export function Chevron() {
  return <Icon name="chev" className="chev" />;
}

export function Switch(props: { checked: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      className="switch"
      aria-checked={props.checked}
      aria-label={props.label}
      disabled={props.disabled}
      onClick={() => props.onChange(!props.checked)}
    >
      <span className="track">
        <span className="knob" />
      </span>
    </button>
  );
}

// Stepper is a number changed one at a time: + and −, held down to go on,
// or typed. Empty (null) is the number's "none": no limit, no end, any.
export function Stepper(props: {
  label: string;
  value: number | null;
  onChange: (v: number | null) => void;
  unit: string;
  empty: string;
  more: string;
  less: string;
  fromEmpty: number;
  min?: number;
  max?: number;
  decimals?: number;
  changed?: boolean;
}) {
  const { lang } = useLang();
  const min = props.min ?? 1;
  const max = props.max ?? Number.MAX_SAFE_INTEGER;
  const show = (v: number | null) => (v === null ? "" : fmt.plain(lang, v, props.decimals ?? 0));
  const [text, setText] = useState(show(props.value));
  const [typing, setTyping] = useState(false);
  const value = useRef(props.value);
  value.current = props.value;
  const onChange = useRef(props.onChange);
  onChange.current = props.onChange;
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => {
    if (!typing) setText(show(props.value));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.value, typing, lang]);
  useEffect(() => () => clearTimeout(timer.current), []);

  const next = (v: number | null, by: 1 | -1): number | null => {
    if (v === null) return by > 0 ? Math.min(max, Math.max(min, props.fromEmpty)) : null;
    const n = by > 0 ? Math.floor(v) + 1 : Math.ceil(v) - 1;
    if (n < min || n > max) return v;
    return n;
  };
  const step = (by: 1 | -1) => {
    const n = next(value.current, by);
    if (n !== value.current) onChange.current(n);
    return n !== value.current;
  };
  const stop = () => clearTimeout(timer.current);
  // Held down: once, then again and again, sooner each time.
  const hold = (by: 1 | -1) => {
    stop();
    if (!step(by)) return;
    let wait = 380;
    const again = () => {
      if (!step(by)) return;
      wait = Math.max(35, wait * 0.82);
      timer.current = setTimeout(again, wait);
    };
    timer.current = setTimeout(again, wait);
  };
  const button = (by: 1 | -1) => {
    const can = next(props.value, by) !== props.value;
    return (
      <button
        type="button"
        aria-label={by > 0 ? props.more : props.less}
        disabled={!can}
        onPointerDown={(e) => {
          if (e.button !== 0) return;
          e.preventDefault();
          hold(by);
        }}
        onPointerUp={stop}
        onPointerLeave={stop}
        onPointerCancel={stop}
        onContextMenu={(e) => e.preventDefault()}
        // A key (Enter, Space) clicks without a pointer: once.
        onClick={(e) => e.detail === 0 && step(by)}
      >
        <Icon name={by > 0 ? "plus" : "minus"} />
      </button>
    );
  };
  return (
    <div className={props.changed ? "stepper changed" : "stepper"}>
      <div className="stepper-box">
        {button(1)}
        <input
          aria-label={props.label}
          inputMode={props.decimals ? "decimal" : "numeric"}
          value={text}
          placeholder={props.empty}
          onFocus={(e) => {
            setTyping(true);
            e.target.select();
          }}
          onBlur={() => setTyping(false)}
          onChange={(e) => {
            setText(e.target.value);
            const n = fmt.parseNumber(e.target.value);
            if (n === null) props.onChange(null);
            else if (!Number.isNaN(n)) props.onChange(Math.min(max, Math.max(0, props.decimals ? n : Math.round(n))));
          }}
        />
        {button(-1)}
      </div>
      <span className="unit">{props.unit}</span>
    </div>
  );
}

// SaveBar says what has been changed and not yet kept, with the two ways
// out: keep it, or leave it.
export function SaveBar(props: { lines: string[]; busy?: boolean; cannot?: boolean; onSave: () => void; onCancel: () => void }) {
  const { t } = useLang();
  return (
    <div className="save-bar" role="region" aria-label={t("unsaved")}>
      <p className="what">
        {props.lines.map((l, i) => (
          <span key={i}>
            {l}
            {i < props.lines.length - 1 && <br />}
          </span>
        ))}
      </p>
      <button type="button" className="ghost" onClick={props.onCancel} disabled={props.busy}>
        {t("cancel")}
      </button>
      <button type="button" className="primary" onClick={props.onSave} disabled={props.busy || props.cannot}>
        {props.busy ? t("saving") : t("save")}
      </button>
    </div>
  );
}

// Sheet is a panel over the screen: from the bottom on a phone, in the
// middle on a wide screen. Escape and the backdrop close it.
export function Sheet(props: { title: string; onClose: () => void; children: ReactNode; wide?: boolean; titleDir?: "ltr" | "auto" }) {
  const { t } = useLang();
  const ref = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const close = useRef(props.onClose);
  close.current = props.onClose;
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    // A form's first field; a sheet that shows something, itself.
    const first = ref.current?.querySelector<HTMLElement>("form input:not([readonly]):not([type=checkbox]), form textarea:not([readonly]), form select") ?? ref.current;
    first?.focus({ preventScroll: first === ref.current });
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close.current();
    };
    document.addEventListener("keydown", onKey);
    document.body.classList.add("sheet-open");
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.classList.remove("sheet-open");
      before?.focus?.();
    };
  }, []);
  return (
    <div className="backdrop" onMouseDown={(e) => e.target === e.currentTarget && props.onClose()}>
      <div className={props.wide ? "sheet wide" : "sheet"} role="dialog" aria-modal="true" aria-labelledby={titleId} ref={ref} tabIndex={-1}>
        <header className="sheet-head">
          <h2 id={titleId}>{props.titleDir ? <bdi dir={props.titleDir}>{props.title}</bdi> : props.title}</h2>
          <button className="icon" onClick={props.onClose} aria-label={t("close")}>
            <Icon name="close" />
          </button>
        </header>
        <div className="sheet-body">{props.children}</div>
      </div>
    </div>
  );
}

// Actions is a list of things to do, in a sheet: what a ⋯ opens.
export function Actions(props: { title: string; titleDir?: "ltr" | "auto"; onClose: () => void; items: { label: string; sub?: string; danger?: boolean; onClick: () => void }[] }) {
  return (
    <Sheet title={props.title} onClose={props.onClose} titleDir={props.titleDir}>
      <ul className="group">
        {props.items.map((it) => (
          <li key={it.label}>
            <button className={it.danger ? "item danger-row" : "item"} onClick={it.onClick}>
              <span className="what">
                <span className="title">{it.label}</span>
                {it.sub && <span className="sub">{it.sub}</span>}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </Sheet>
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
  code?: boolean;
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
        <textarea
          {...common}
          className={props.code ? "code" : undefined}
          rows={props.code ? 16 : 3}
          onChange={(e) => props.onChange(e.target.value)}
          spellCheck={false}
        />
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

export function Confirm(props: { text: string; danger?: boolean; yes?: string; onYes: () => Promise<void> | void; onNo: () => void }) {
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
          className={props.danger ? "danger filled" : "primary"}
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
          {props.yes ?? t("confirm")}
        </button>
        <button className="ghost" onClick={props.onNo} disabled={busy}>
          {t("cancel")}
        </button>
      </div>
    </div>
  );
}

// Qr is a link as a code the app scans: dark on white, in either theme.
export function Qr({ text, size = 112 }: { text: string; size?: number }) {
  const { t } = useLang();
  const [src, setSrc] = useState("");
  useEffect(() => {
    let live = true;
    QRCode.toDataURL(text, { margin: 1, width: 480, errorCorrectionLevel: "M", color: { dark: "#141B3D", light: "#FFFFFF" } })
      .then((url) => live && setSrc(url))
      .catch(() => live && setSrc(""));
    return () => {
      live = false;
    };
  }, [text]);
  return (
    <div className={src ? "qr" : "qr empty"} style={{ inlineSize: size, blockSize: size }}>
      {src && <img src={src} alt={t("qrHelp")} width={size - 12} height={size - 12} />}
    </div>
  );
}

// copyText puts text on the clipboard, by the old way where the new one
// is not allowed (a page over plain HTTP).
export async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
    return;
  } catch {
    const el = document.createElement("textarea");
    el.value = text;
    el.setAttribute("readonly", "");
    el.style.position = "fixed";
    el.style.opacity = "0";
    document.body.appendChild(el);
    el.select();
    document.execCommand?.("copy");
    el.remove();
  }
}

// CopyButton copies text and says so for a moment.
export function CopyButton(props: { text: string; label: string; className?: string; icon?: boolean }) {
  const { t } = useLang();
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className={props.className}
      onClick={async () => {
        await copyText(props.text);
        setCopied(true);
        setTimeout(() => setCopied(false), 1800);
      }}
    >
      {props.icon && <Icon name={copied ? "check" : "copy"} />}
      {copied ? t("copied") : props.label}
    </button>
  );
}

// LinkBox shows a link, with a button that copies it and, where the
// phone can, one that shares it.
export function LinkBox({ link, open }: { link: string; open?: boolean }) {
  const { t } = useLang();
  const share = typeof navigator.share === "function";
  return (
    <div className="linkbox">
      <input readOnly value={link} dir="ltr" onFocus={(e) => e.target.select()} aria-label={t("link")} />
      <div className="row">
        <CopyButton text={link} label={t("copy")} className="primary" icon />
        {share && (
          <button type="button" onClick={() => navigator.share({ text: link }).catch(() => {})}>
            <Icon name="share" />
            {t("share")}
          </button>
        )}
        {open && (
          <a className="button outline" href={link} target="_blank" rel="noreferrer">
            <Icon name="page" />
            {t("open")}
          </a>
        )}
      </div>
    </div>
  );
}

// Logo is the Novra app's own icon: a way with a stop at each end, from
// the device, below, to the internet, above; also the letter N.
export function Logo({ className }: { className?: string }) {
  return (
    <svg className={className ?? "logo"} viewBox="4 4 100 100" aria-hidden="true" style={{ stroke: "none" }}>
      <rect x="4" y="4" width="100" height="100" rx="24" fill="#1E2F7A" />
      <path d="M40,71 L40,38 L68,70 L68,37" fill="none" stroke="#FFFFFF" strokeWidth="6" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="40" cy="71" r="6" fill="#FFFFFF" />
      <circle cx="68" cy="37" r="7.5" fill="#FFFFFF" />
      <circle cx="68" cy="37" r="5" fill="#12A5A0" />
    </svg>
  );
}

// UsageChart is what was moved each day, the oldest on the left, as bars
// as tall as the most moved in a day. A day tapped says what it moved;
// none tapped, the days say it in all.
export function UsageChart({ days, label }: { days: { day: string; bytes: number }[]; label: string }) {
  const { lang, t } = useLang();
  const [at, setAt] = useState<number | null>(null);
  const most = days.reduce((m, d) => Math.max(m, d.bytes), 0);
  const total = days.reduce((n, d) => n + d.bytes, 0);
  if (days.length === 0 || most === 0) return <p className="quiet small chart-empty">{t("nothingUsedDays", { n: fmt.number(lang, days.length || 30) })}</p>;
  const w = 300;
  const h = 96;
  const gap = 2;
  const bar = (w - gap * (days.length - 1)) / days.length;
  const day = (s: string) => fmt.dayMonth(lang, new Date(s + "T12:00:00Z"));
  const shown = at === null ? null : days[at];
  return (
    <figure className="usage-chart">
      <figcaption className="small">
        {shown ? (
          <>
            <span className="quiet">{day(shown.day)}</span> <strong>{fmt.bytes(lang, shown.bytes)}</strong>
          </>
        ) : (
          <>
            <span className="quiet">{t("inDays", { n: fmt.number(lang, days.length) })}</span> <strong>{fmt.bytes(lang, total)}</strong>
          </>
        )}
      </figcaption>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" role="img" aria-label={label} style={{ direction: "ltr" }} onPointerLeave={() => setAt(null)}>
        {days.map((d, i) => {
          const bh = d.bytes > 0 ? Math.max(2, (d.bytes / most) * (h - 2)) : 0.8;
          return (
            <rect
              key={d.day}
              className={i === at ? "day at" : i === days.length - 1 ? "day today" : "day"}
              x={i * (bar + gap)}
              y={h - bh}
              width={bar}
              height={bh}
              rx={1.5}
              onPointerEnter={() => setAt(i)}
              onClick={() => setAt(at === i ? null : i)}
            >
              <title>{`${day(d.day)}: ${fmt.bytes(lang, d.bytes)}`}</title>
            </rect>
          );
        })}
      </svg>
      <div className="axis quiet small" dir="ltr">
        <span>{day(days[0].day)}</span>
        <span>{day(days[days.length - 1].day)}</span>
      </div>
    </figure>
  );
}
