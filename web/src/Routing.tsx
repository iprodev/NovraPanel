// SPDX-License-Identifier: AGPL-3.0-or-later
// A server's routing: the proxies it may send destinations through (such
// as LightWarp's pool of WARP connections), the rules that say which, and
// where everything else goes. It is changed here and saved whole.

import { useEffect, useId, useState, type FormEvent } from "react";
import { api, type Outbound, type Routing, type Rule } from "./api";
import { ErrorLine, Field, Sheet, useErrorText, useLang } from "./ui";

const split = (s: string) =>
  s
    .split(/[\s,،]+/)
    .map((x) => x.trim())
    .filter(Boolean);

// A name in a form of its own (geosite:, full:, keyword:) fits as a
// domain; a plain one with the names under it.
function domainsOf(s: string): Pick<Rule, "domain" | "domain_suffix"> {
  const all = split(s);
  const domain = all.filter((d) => d.includes(":"));
  const suffix = all.filter((d) => !d.includes(":"));
  return { domain: domain.length ? domain : undefined, domain_suffix: suffix.length ? suffix : undefined };
}

export function RoutingSheet({ serverId, serverName, onClose }: { serverId: string; serverName: string; onClose: () => void }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [routing, setRouting] = useState<Routing | null>(null);
  const [saved, setSaved] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [adding, setAdding] = useState<"" | "proxy" | "rule">("");

  useEffect(() => {
    api.routing(serverId).then(
      (r) => {
        setRouting(r);
        setSaved(JSON.stringify(r));
      },
      (e) => setError(errorText(e)),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverId]);

  if (!routing) {
    return (
      <Sheet title={t("routing")} onClose={onClose} wide>
        {error ? <ErrorLine text={error} /> : <p className="quiet">{t("loading")}</p>}
      </Sheet>
    );
  }

  const rules = routing.rules ?? [];
  const outbounds = routing.outbounds ?? [];
  const targets = ["direct", "block", ...outbounds.map((o) => o.tag)];
  const outNames = { direct: t("outDirect"), block: t("outBlock") } as Record<string, string>;
  const change = (r: Routing) => setRouting({ ...r });
  const dirty = JSON.stringify(routing) !== saved;

  const save = async () => {
    setBusy(true);
    setError("");
    try {
      const r = await api.setRouting(serverId, routing);
      setRouting(r);
      setSaved(JSON.stringify(r));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const move = (i: number, by: number) => {
    const list = [...rules];
    const [r] = list.splice(i, 1);
    list.splice(i + by, 0, r);
    change({ ...routing, rules: list });
  };

  return (
    <Sheet title={`${t("routing")} · ${serverName}`} onClose={onClose} wide>
      <p className="quiet small">{t("routingHelp")}</p>

      <section className="routing-part">
        <div className="part-head">
          <h3>{t("proxies")}</h3>
          <button onClick={() => setAdding("proxy")}>{t("addProxy")}</button>
        </div>
        {outbounds.length === 0 && <p className="quiet">{t("noProxies")}</p>}
        <ul className="plain-list">
          {outbounds.map((o) => (
            <li key={o.tag} className="item">
              <div>
                <strong dir="ltr">{o.tag}</strong> <span className="tag">{o.type.toUpperCase()}</span>
                <p className="quiet small" dir="ltr">
                  {o.servers.join(", ")}
                  {o.username ? ` · ${o.username}` : ""}
                </p>
              </div>
              <button
                className="ghost"
                onClick={() =>
                  change({
                    ...routing,
                    outbounds: outbounds.filter((x) => x.tag !== o.tag),
                    rules: rules.filter((r) => r.outbound !== o.tag),
                    default: routing.default === o.tag ? "" : routing.default,
                  })
                }
              >
                {t("remove")}
              </button>
            </li>
          ))}
        </ul>
      </section>

      <section className="routing-part">
        <div className="part-head">
          <h3>{t("rules")}</h3>
          <button onClick={() => setAdding("rule")}>{t("addRule")}</button>
        </div>
        {rules.length === 0 && <p className="quiet">{t("noRules")}</p>}
        <ol className="plain-list rules">
          {rules.map((r, i) => (
            <li key={i} className="item">
              <div>
                <p dir="ltr" className="what">
                  {describe(r) || t("everything")}
                </p>
                <p className="small">
                  → <strong>{outNames[r.outbound] ?? r.outbound}</strong>
                </p>
              </div>
              <div className="row tight">
                <button className="icon ghost" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t("moveUp")}>
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M6 15l6-6 6 6" />
                  </svg>
                </button>
                <button className="icon ghost" disabled={i === rules.length - 1} onClick={() => move(i, 1)} aria-label={t("moveDown")}>
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M6 9l6 6 6-6" />
                  </svg>
                </button>
                <button className="ghost" onClick={() => change({ ...routing, rules: rules.filter((_, j) => j !== i) })}>
                  {t("remove")}
                </button>
              </div>
            </li>
          ))}
        </ol>
      </section>

      <section className="routing-part">
        <Choice
          label={t("everythingElse")}
          value={routing.default || "direct"}
          options={targets}
          names={outNames}
          onChange={(v) => change({ ...routing, default: v === "direct" ? "" : v })}
        />
      </section>

      <ErrorLine text={error} />
      <div className="row">
        <button className="primary" onClick={save} disabled={busy || !dirty}>
          {busy ? t("saving") : dirty ? t("saveRouting") : t("saved")}
        </button>
        {dirty && (
          <button onClick={() => setRouting(JSON.parse(saved))} disabled={busy}>
            {t("undo")}
          </button>
        )}
      </div>

      {adding === "proxy" && (
        <AddProxy
          taken={targets}
          onClose={() => setAdding("")}
          onAdd={(o) => {
            change({ ...routing, outbounds: [...outbounds, o] });
            setAdding("");
          }}
        />
      )}
      {adding === "rule" && (
        <AddRule
          targets={targets}
          onClose={() => setAdding("")}
          onAdd={(r) => {
            change({ ...routing, rules: [...rules, r] });
            setAdding("");
          }}
        />
      )}
    </Sheet>
  );
}

function describe(r: Rule): string {
  const parts: string[] = [];
  const add = (list?: string[]) => list?.length && parts.push(list.join(", "));
  add(r.domain_suffix);
  add(r.domain);
  add(r.ip);
  add(r.list);
  if (r.port?.length) parts.push(`port ${r.port.join(", ")}`);
  if (r.network) parts.push(r.network.toUpperCase());
  return parts.join(" · ");
}

function Choice(props: { label: string; value: string; options: string[]; onChange: (v: string) => void; names?: Record<string, string> }) {
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{props.label}</label>
      <select id={id} value={props.value} onChange={(e) => props.onChange(e.target.value)} dir="auto">
        {props.options.map((o) => (
          <option key={o} value={o}>
            {props.names?.[o] ?? o}
          </option>
        ))}
      </select>
    </div>
  );
}

function AddProxy(props: { taken: string[]; onClose: () => void; onAdd: (o: Outbound) => void }) {
  const { t } = useLang();
  const [tag, setTag] = useState(props.taken.includes("lightwarp") ? "" : "lightwarp");
  const [type, setType] = useState<"socks5" | "http">("socks5");
  const [servers, setServers] = useState("127.0.0.1:1080");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const name = tag.trim();
    if (!/^[a-z0-9_-]{1,64}$/.test(name)) return setError(t("tagHelp"));
    if (props.taken.includes(name)) return setError(t("tagTaken"));
    const list = split(servers);
    if (list.length === 0 || list.some((s) => !/^.+:\d{1,5}$/.test(s))) return setError(t("serversHelp"));
    props.onAdd({ tag: name, type, servers: list, username: username.trim() || undefined, password: username.trim() ? password : undefined });
  };
  return (
    <Sheet title={t("addProxy")} onClose={props.onClose}>
      <form className="form" onSubmit={submit}>
        <Field label={t("proxyName")} hint={t("tagHelp")} value={tag} onChange={setTag} dir="ltr" required />
        <Choice label={t("proxyType")} value={type} options={["socks5", "http"]} names={{ socks5: "SOCKS5", http: "HTTP" }} onChange={(v) => setType(v as "socks5" | "http")} />
        <Field label={t("proxyServers")} hint={t("serversHelp")} value={servers} onChange={setServers} dir="ltr" multiline />
        <div className="pair">
          <Field label={`${t("name")} (${t("optional")})`} value={username} onChange={setUsername} dir="ltr" />
          <Field label={t("password")} value={password} onChange={setPassword} dir="ltr" type="password" />
        </div>
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit">
            {t("add")}
          </button>
          <button type="button" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

function AddRule(props: { targets: string[]; onClose: () => void; onAdd: (r: Rule) => void }) {
  const { t } = useLang();
  const [outbound, setOutbound] = useState(props.targets.find((x) => x !== "direct" && x !== "block") ?? "block");
  const [domains, setDomains] = useState("");
  const [ips, setIps] = useState("");
  const [lists, setLists] = useState("");
  const [ports, setPorts] = useState("");
  const [network, setNetwork] = useState("");
  const [error, setError] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r: Rule = {
      ...domainsOf(domains),
      ip: split(ips).length ? split(ips) : undefined,
      list: split(lists).length ? split(lists) : undefined,
      port: split(ports).length ? split(ports) : undefined,
      network: network || undefined,
      outbound,
    };
    if (!r.domain && !r.domain_suffix && !r.ip && !r.list && !r.port && !r.network) return setError(t("ruleEmpty"));
    props.onAdd(r);
  };
  return (
    <Sheet title={t("addRule")} onClose={props.onClose}>
      <form className="form" onSubmit={submit}>
        <Choice label={t("sendTo")} value={outbound} options={props.targets} names={{ direct: t("outDirect"), block: t("outBlock") }} onChange={setOutbound} />
        <Field label={t("ruleDomains")} hint={t("ruleDomainsHelp")} value={domains} onChange={setDomains} dir="ltr" multiline placeholder="openai.com, geosite:netflix" />
        <Field label={t("ruleIps")} hint={t("ruleIpsHelp")} value={ips} onChange={setIps} dir="ltr" placeholder="1.2.3.0/24, geoip:ir" />
        <div className="pair">
          <Field label={t("ruleLists")} value={lists} onChange={setLists} dir="ltr" placeholder="ir, private" />
          <Field label={t("rulePorts")} value={ports} onChange={setPorts} dir="ltr" placeholder="443, 8000-8100" />
        </div>
        <Choice label={t("ruleNetwork")} value={network} options={["", "tcp", "udp"]} names={{ "": t("both"), tcp: "TCP", udp: "UDP" }} onChange={setNetwork} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit">
            {t("add")}
          </button>
          <button type="button" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}
