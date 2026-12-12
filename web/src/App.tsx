// SPDX-License-Identifier: AGPL-3.0-or-later
// The page: signed in or not, which screen (by the address's hash, so that
// the phone's back button goes back), and its look.

import { useEffect, useState } from "react";
import { api, onSignedOut, type Me } from "./api";
import { saveLang, savedLang, translate, type Lang } from "./i18n";
import { Icon, LangContext, Logo, useLang } from "./ui";
import { Login } from "./Login";
import { Servers } from "./Servers";
import { ServerPage } from "./ServerPage";
import { Settings } from "./Settings";
import { Customers } from "./Customers";

export type Tab = "status" | "ways" | "routing";

export type Route =
  | { screen: "customers"; id?: string; server?: string }
  | { screen: "servers" }
  | { screen: "server"; id: string; tab: Tab }
  | { screen: "settings" };

export function parseRoute(hash: string): Route {
  const parts = hash.replace(/^#\/?/, "").split("/").map(decodeURIComponent);
  if (parts[0] === "s" && parts[1]) {
    const tab: Tab = parts[2] === "ways" || parts[2] === "routing" ? parts[2] : "status";
    return { screen: "server", id: parts[1], tab };
  }
  if (parts[0] === "s") return { screen: "servers" };
  if (parts[0] === "settings") return { screen: "settings" };
  if (parts[0] === "c" && parts[1] === "on" && parts[2]) return { screen: "customers", server: parts[2] };
  if (parts[0] === "c" && parts[1]) return { screen: "customers", id: parts[1] };
  return { screen: "customers" };
}

export function href(r: Route): string {
  switch (r.screen) {
    case "server":
      return `#/s/${encodeURIComponent(r.id)}${r.tab === "status" ? "" : "/" + r.tab}`;
    case "servers":
      return "#/s";
    case "settings":
      return "#/settings";
    default:
      if (r.id) return `#/c/${encodeURIComponent(r.id)}`;
      if (r.server) return `#/c/on/${encodeURIComponent(r.server)}`;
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

export type Theme = "system" | "light" | "dark";

function savedTheme(): Theme {
  try {
    const v = localStorage.getItem("novra-panel-theme");
    if (v === "light" || v === "dark") return v;
  } catch {
    // no storage here: the device decides
  }
  return "system";
}

// useTheme keeps the page's look: the device's, or the one chosen.
function useTheme(): [Theme, (t: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(savedTheme);
  useEffect(() => {
    const dark = matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      const on = theme === "dark" || (theme === "system" && dark.matches);
      document.documentElement.dataset.theme = on ? "dark" : "light";
    };
    apply();
    dark.addEventListener("change", apply);
    return () => dark.removeEventListener("change", apply);
  }, [theme]);
  const change = (t: Theme) => {
    setTheme(t);
    try {
      if (t === "system") localStorage.removeItem("novra-panel-theme");
      else localStorage.setItem("novra-panel-theme", t);
    } catch {
      // kept for this visit alone
    }
  };
  return [theme, change];
}

export function App() {
  const [lang, setLang] = useState<Lang>(savedLang);
  const [theme, setTheme] = useTheme();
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

  // A screen is shown from its top.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [route.screen, route.screen === "server" ? route.id : "", route.screen === "customers" ? route.id : ""]);

  const changeLang = (l: Lang) => {
    setLang(l);
    saveLang(l);
  };

  let screen;
  if (me === undefined) screen = <div className="loading" />;
  else if (me === null) screen = <Login onSignedIn={setMe} lang={lang} onLang={changeLang} />;
  else if (route.screen === "server") screen = <ServerPage id={route.id} tab={route.tab} />;
  else if (route.screen === "servers") screen = <Servers />;
  else if (route.screen === "settings")
    screen = <Settings me={me} lang={lang} onLang={changeLang} theme={theme} onTheme={setTheme} onSignedOut={() => setMe(null)} />;
  else screen = <Customers open={route.id} server={route.server} />;

  // Screens below another (one customer, one server) have the way back
  // instead of the bar, on a phone.
  const sub = route.screen === "server" || (route.screen === "customers" && !!route.id);
  return (
    <LangContext.Provider value={lang}>
      {me ? (
        <div className={sub ? "frame sub" : "frame"}>
          <Rail route={route} version={me.version} />
          <main className="main">{screen}</main>
          <BottomNav route={route} />
        </div>
      ) : (
        screen
      )}
    </LangContext.Provider>
  );
}

const places = [
  { screen: "customers", icon: "people", word: "customers" },
  { screen: "servers", icon: "servers", word: "servers" },
  { screen: "settings", icon: "settings", word: "settings" },
] as const;

function isAt(route: Route, screen: string) {
  return route.screen === screen || (screen === "servers" && route.screen === "server");
}

function Rail({ route, version }: { route: Route; version: string }) {
  const { t } = useLang();
  return (
    <aside className="rail">
      <a className="mark" href="#/">
        <Logo />
        <span>NovraPanel</span>
      </a>
      <nav aria-label={t("places")}>
        {places.map((p) => (
          <a key={p.screen} href={href({ screen: p.screen } as Route)} aria-current={isAt(route, p.screen) ? "page" : undefined}>
            <Icon name={p.icon} />
            <span>{t(p.word)}</span>
          </a>
        ))}
      </nav>
      <span className="version" dir="ltr">
        NovraPanel {version || "dev"}
      </span>
    </aside>
  );
}

function BottomNav({ route }: { route: Route }) {
  const { t } = useLang();
  return (
    <nav className="bottom-nav" aria-label={t("places")}>
      {places.map((p) => (
        <a key={p.screen} href={href({ screen: p.screen } as Route)} aria-current={isAt(route, p.screen) ? "page" : undefined}>
          <Icon name={p.icon} />
          {t(p.word)}
        </a>
      ))}
    </nav>
  );
}
