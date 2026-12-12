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
import { Resellers } from "./Resellers";
import { Reports } from "./Reports";

export type Tab = "status" | "ways" | "routing";

export type Route =
  | { screen: "customers"; id?: string; server?: string; owner?: string }
  | { screen: "servers" }
  | { screen: "server"; id: string; tab: Tab }
  | { screen: "resellers"; id?: string }
  | { screen: "reports"; server?: string }
  | { screen: "settings" };

export function parseRoute(hash: string): Route {
  const parts = hash.replace(/^#\/?/, "").split("/").map(decodeURIComponent);
  if (parts[0] === "s" && parts[1]) {
    const tab: Tab = parts[2] === "ways" || parts[2] === "routing" ? parts[2] : "status";
    return { screen: "server", id: parts[1], tab };
  }
  if (parts[0] === "s") return { screen: "servers" };
  if (parts[0] === "settings") return { screen: "settings" };
  if (parts[0] === "r") return { screen: "resellers", id: parts[1] || undefined };
  if (parts[0] === "reports") return { screen: "reports", server: parts[1] || undefined };
  if (parts[0] === "c" && parts[1] === "by" && parts[2]) return { screen: "customers", owner: parts[2] };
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
    case "resellers":
      return r.id ? `#/r/${encodeURIComponent(r.id)}` : "#/r";
    case "reports":
      return r.server ? `#/reports/${encodeURIComponent(r.server)}` : "#/reports";
    default:
      if (r.id) return `#/c/${encodeURIComponent(r.id)}`;
      if (r.server) return `#/c/on/${encodeURIComponent(r.server)}`;
      if (r.owner) return `#/c/by/${encodeURIComponent(r.owner)}`;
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
  }, [route.screen, route.screen === "server" || route.screen === "customers" || route.screen === "resellers" ? route.id : ""]);

  const changeLang = (l: Lang) => {
    setLang(l);
    saveLang(l);
  };

  // A reseller has their customers and their settings alone.
  const owner = me?.role !== "reseller";
  const at: Route = !owner && route.screen !== "customers" && route.screen !== "settings" ? { screen: "customers" } : route;
  const refreshMe = () => api.me().then(setMe, () => {});

  let screen;
  if (me === undefined) screen = <div className="loading" />;
  else if (me === null) screen = <Login onSignedIn={setMe} lang={lang} onLang={changeLang} />;
  else if (at.screen === "server") screen = <ServerPage id={at.id} tab={at.tab} />;
  else if (at.screen === "servers") screen = <Servers />;
  else if (at.screen === "resellers") screen = <Resellers open={at.id} />;
  else if (at.screen === "reports") screen = <Reports server={at.server} />;
  else if (at.screen === "settings")
    screen = <Settings me={me} lang={lang} onLang={changeLang} theme={theme} onTheme={setTheme} onSignedOut={() => setMe(null)} />;
  else screen = <Customers me={me} open={at.id} server={at.server} owner={at.owner} onCredit={refreshMe} />;

  // Screens below another (one customer, one server, one reseller, the
  // reports) have the way back instead of the bar, on a phone.
  const sub = at.screen === "server" || at.screen === "reports" || ((at.screen === "customers" || at.screen === "resellers") && !!at.id);
  const places = owner ? ownerPlaces : resellerPlaces;
  return (
    <LangContext.Provider value={lang}>
      {me ? (
        <div className={sub ? "frame sub" : "frame"}>
          <Rail route={at} version={me.version} places={places} />
          <main className="main">{screen}</main>
          <BottomNav route={at} places={places} />
        </div>
      ) : (
        screen
      )}
    </LangContext.Provider>
  );
}

type Place = { screen: "customers" | "servers" | "resellers" | "settings"; icon: "people" | "servers" | "resellers" | "settings"; word: "customers" | "servers" | "resellers" | "settings" };

const ownerPlaces: Place[] = [
  { screen: "customers", icon: "people", word: "customers" },
  { screen: "servers", icon: "servers", word: "servers" },
  { screen: "resellers", icon: "resellers", word: "resellers" },
  { screen: "settings", icon: "settings", word: "settings" },
];

const resellerPlaces: Place[] = [
  { screen: "customers", icon: "people", word: "customers" },
  { screen: "settings", icon: "settings", word: "settings" },
];

function isAt(route: Route, screen: string) {
  return route.screen === screen || (screen === "servers" && (route.screen === "server" || route.screen === "reports"));
}

function Rail({ route, version, places }: { route: Route; version: string; places: Place[] }) {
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

function BottomNav({ route, places }: { route: Route; places: Place[] }) {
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
