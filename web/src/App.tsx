// SPDX-License-Identifier: AGPL-3.0-or-later
// The page: signed in or not, and which screen, by the address's hash so
// that the phone's back button goes back.

import { useEffect, useState } from "react";
import { api, onSignedOut, type Me } from "./api";
import { saveLang, savedLang, translate, type Lang } from "./i18n";
import { LangContext, Logo, useLang } from "./ui";
import { Login } from "./Login";
import { Servers } from "./Servers";
import { ServerPage } from "./ServerPage";
import { Settings } from "./Settings";
import { Customers } from "./Customers";

export type Route =
  | { screen: "servers" }
  | { screen: "server"; id: string; user?: string }
  | { screen: "customers"; id?: string }
  | { screen: "settings" };

export function parseRoute(hash: string): Route {
  const parts = hash.replace(/^#\/?/, "").split("/").map(decodeURIComponent);
  if (parts[0] === "s" && parts[1]) return { screen: "server", id: parts[1], user: parts[2] === "u" ? parts[3] : undefined };
  if (parts[0] === "settings") return { screen: "settings" };
  if (parts[0] === "c") return { screen: "customers", id: parts[1] || undefined };
  return { screen: "servers" };
}

export function href(r: Route): string {
  switch (r.screen) {
    case "server":
      return `#/s/${encodeURIComponent(r.id)}${r.user ? `/u/${encodeURIComponent(r.user)}` : ""}`;
    case "settings":
      return "#/settings";
    case "customers":
      return r.id ? `#/c/${encodeURIComponent(r.id)}` : "#/c";
    default:
      return "#/";
  }
}

export function go(r: Route, replace = false) {
  if (replace) history.replaceState(null, "", href(r));
  else location.hash = href(r);
  window.dispatchEvent(new HashChangeEvent("hashchange"));
}

function useRoute(): Route {
  const [route, setRoute] = useState(() => parseRoute(location.hash));
  useEffect(() => {
    const on = () => setRoute(parseRoute(location.hash));
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);
  return route;
}

export function App() {
  const [lang, setLang] = useState<Lang>(savedLang);
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  const route = useRoute();

  useEffect(() => {
    document.documentElement.lang = lang;
    document.documentElement.dir = lang === "fa" ? "rtl" : "ltr";
    document.title = translate(lang, "appName");
  }, [lang]);

  useEffect(() => {
    onSignedOut(() => setMe(null));
    api.me().then(setMe, () => setMe(null));
  }, []);

  const changeLang = (l: Lang) => {
    setLang(l);
    saveLang(l);
  };

  let screen;
  if (me === undefined) screen = <div className="loading" />;
  else if (me === null) screen = <Login onSignedIn={setMe} lang={lang} onLang={changeLang} />;
  else if (route.screen === "server") screen = <ServerPage id={route.id} user={route.user} />;
  else if (route.screen === "customers") screen = <Customers open={route.id} />;
  else if (route.screen === "settings")
    screen = <Settings me={me} lang={lang} onLang={changeLang} onSignedOut={() => setMe(null)} />;
  else screen = <Servers />;

  return (
    <LangContext.Provider value={lang}>
      {me ? (
        <div className="frame">
          <TopBar route={route} />
          <main className="main">{screen}</main>
        </div>
      ) : (
        screen
      )}
    </LangContext.Provider>
  );
}

function TopBar({ route }: { route: Route }) {
  const { t } = useLang();
  return (
    <header className="topbar">
      <a className="mark" href={href({ screen: "servers" })} aria-label="NovraPanel">
        <Logo />
        <span>NovraPanel</span>
      </a>
      <nav>
        <a href={href({ screen: "servers" })} aria-current={route.screen === "servers" || route.screen === "server" ? "page" : undefined}>
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <rect x="4" y="4" width="16" height="6" rx="1.5" />
            <rect x="4" y="14" width="16" height="6" rx="1.5" />
            <path d="M8 7h.01M8 17h.01" />
          </svg>
          <span className="label">{t("servers")}</span>
        </a>
        <a href={href({ screen: "customers" })} aria-current={route.screen === "customers" ? "page" : undefined}>
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="9" cy="8" r="3.2" />
            <path d="M3.5 19c.8-3.2 3-5 5.5-5s4.7 1.8 5.5 5" />
            <path d="M15.5 5.2a3 3 0 0 1 0 5.6M17.5 14.4c1.5.7 2.6 2.4 3 4.6" />
          </svg>
          <span className="label">{t("customers")}</span>
        </a>
        <a href={href({ screen: "settings" })} aria-current={route.screen === "settings" ? "page" : undefined}>
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 7h10M18 7h2M4 17h2M10 17h10" />
            <circle cx="16" cy="7" r="2" />
            <circle cx="8" cy="17" r="2" />
          </svg>
          <span className="label">{t("settings")}</span>
        </a>
      </nav>
    </header>
  );
}
