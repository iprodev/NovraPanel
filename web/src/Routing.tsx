// SPDX-License-Identifier: AGPL-3.0-or-later
// A server's routing, as the app's: simple, where the proxies it may send
// destinations through (such as LightWarp's pool of WARP connections),
// the rules that say which, in order, and where everything else goes are
// made with taps; or advanced, the routing itself as JSON, which the
// server checks when it is saved.

import { useEffect, useId, useState, type FormEvent } from "react";
import { api, type Outbound, type Routing, type Rule } from "./api";
import { Chevron, Confirm, ErrorLine, Field, Icon, SaveBar, Sheet, Tag, useErrorText, useLang } from "./ui";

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

const pretty = (r: Routing) => JSON.stringify(r, null, 2);

export function RoutingTab({ serverId }: { serverId: string }) {
  const { t } = useLang();
  const errorText = useErrorText();
  const [routing, setRouting] = useState<Routing | null>(null);
  const [saved, setSaved] = useState("");
  const [mode, setMode] = useState<"simple" | "json">("simple");
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [sheet, setSheet] = useState<"" | "proxy" | "rule" | "default">("");
  const [editing, setEditing] = useState<number | null>(null);

  useEffect(() => {
    api.routing(serverId).then(
      (r) => {
        setRouting(r);
        setSaved(JSON.stringify(r));
        setText(pretty(r));
      },
      (e) => setError(errorText(e)),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverId]);

  if (!routing) return error ? <ErrorLine text={error} /> : <p className="quiet">{t("loading")}</p>;

  // What the JSON says, when it can be read.
  let parsed: Routing | null = null;
  let parseError = "";
  if (mode === "json") {
    try {
      const v = JSON.parse(text);
      if (!v || typeof v !== "object" || Array.isArray(v)) throw new Error(t("jsonNotRouting"));
      parsed = v as Routing;
    } catch (e) {
      parseError = e instanceof Error ? e.message : String(e);
    }
  }
  const current = mode === "json" ? parsed : routing;
  const dirty = mode === "json" ? text !== pretty(JSON.parse(saved || "{}")) : JSON.stringify(routing) !== saved;

  const rules = routing.rules ?? [];
  const outbounds = routing.outbounds ?? [];
  const targets = ["direct", "block", ...outbounds.map((o) => o.tag)];
  const outName = (o: string) => (o === "direct" ? t("outDirect") : o === "block" ? t("outBlock") : o);
  const change = (r: Routing) => {
    setRouting({ ...r });
    setDone(false);
  };

  const switchTo = (m: "simple" | "json") => {
    if (m === mode) return;
    if (m === "json") setText(pretty(routing));
    else if (parsed) setRouting(parsed);
    else return setError(t("jsonFixFirst"));
    setError("");
    setMode(m);
  };

  const save = async () => {
    if (!current) return;
    setBusy(true);
    setError("");
    try {
      const r = await api.setRouting(serverId, current);
      setRouting(r);
      setSaved(JSON.stringify(r));
      setText(pretty(r));
      setDone(true);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const undo = () => {
    const r = JSON.parse(saved) as Routing;
    setRouting(r);
    setText(pretty(r));
    setError("");
  };

  const move = (i: number, by: number) => {
    const list = [...rules];
    const [r] = list.splice(i, 1);
    list.splice(i + by, 0, r);
    change({ ...routing, rules: list });
  };

  return (
    <>
      <div className="segments" role="tablist" aria-label={t("routingMode")}>
        <button role="tab" aria-selected={mode === "simple"} onClick={() => switchTo("simple")}>
          {t("simple")}
        </button>
        <button role="tab" aria-selected={mode === "json"} onClick={() => switchTo("json")}>
          {t("advancedJson")}
        </button>
      </div>

      {mode === "simple" ? (
        <>
          <div className="section-head">
            <h2>{t("rules")}</h2>
          </div>
          <p className="help">{t("rulesOrder")}</p>
          <ol className="group">
            {rules.map((r, i) => (
              <li key={i}>
                <button
                  className="item"
                  onClick={() => {
                    setEditing(i);
                    setSheet("rule");
                  }}
                >
                  <span className="what">
                    <span className="title ltr">
                      {describe(r) || t("everything")}
                    </span>
                  </span>
                  <Tag kind={r.outbound === "block" ? "bad" : r.outbound === "direct" ? "ok" : undefined}>{outName(r.outbound)}</Tag>
                  <Chevron />
                </button>
              </li>
            ))}
            <li>
              <button className="item soft" onClick={() => setSheet("default")}>
                <span className="what">
                  <span className="title strong">{t("everythingElse")}</span>
                </span>
                <Tag kind={(routing.default || "direct") === "block" ? "bad" : (routing.default || "direct") === "direct" ? "ok" : undefined}>{outName(routing.default || "direct")}</Tag>
                <Chevron />
              </button>
            </li>
          </ol>
          <button
            className="dashed"
            onClick={() => {
              setEditing(null);
              setSheet("rule");
            }}
          >
            <Icon name="plus" />
            {t("addRule")}
          </button>

          <div className="section-head">
            <h2>{t("proxies")}</h2>
          </div>
          <p className="help">{t("proxiesHelp")}</p>
          {outbounds.length > 0 && (
            <ul className="group">
              {outbounds.map((o) => (
                <li key={o.tag} className="item">
                  <span className="what">
                    <span className="title strong ltr">
                      {o.tag} <span className="tag">{o.type.toUpperCase()}</span>
                    </span>
                    <span className="sub ltr">
                      {o.servers.join(", ")}
                      {o.username ? `, ${o.username}` : ""}
                    </span>
                  </span>
                  <button
                    className="danger"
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
          )}
          <button className="dashed" onClick={() => setSheet("proxy")}>
            <Icon name="plus" />
            {t("addProxy")}
          </button>
        </>
      ) : (
        <>
          <Field label={t("routingJson")} value={text} onChange={(v) => (setText(v), setDone(false))} dir="ltr" multiline code />
          {parseError ? <p className="error-line">{t("jsonBad", { error: parseError })}</p> : <p className="ok-line">{t("jsonOk")}</p>}
          <details className="note small">
            <summary>{t("jsonFormat")}</summary>
            <p>{t("jsonFormatHelp")}</p>
            <pre dir="ltr">{`{
  "rules": [
    { "domain": ["geosite:category-ads-all"], "outbound": "block" },
    { "domain_suffix": ["openai.com"], "outbound": "lightwarp" }
  ],
  "default": "direct",
  "outbounds": [
    { "tag": "lightwarp", "type": "socks5", "servers": ["127.0.0.1:1080"] }
  ]
}`}</pre>
          </details>
        </>
      )}

      <ErrorLine text={error} />
      {done && !dirty && (
        <p className="ok-line" role="status">
          {t("routingSaved")}
        </p>
      )}
      {dirty && <SaveBar lines={[t("routingUnsaved")]} busy={busy} cannot={mode === "json" && !parsed} onSave={save} onCancel={undo} />}

      {sheet === "proxy" && (
        <AddProxy
          taken={targets}
          onClose={() => setSheet("")}
          onAdd={(o) => {
            change({ ...routing, outbounds: [...outbounds, o] });
            setSheet("");
          }}
        />
      )}
      {sheet === "rule" && (
        <RuleSheet
          rule={editing === null ? undefined : rules[editing]}
          index={editing}
          count={rules.length}
          targets={targets}
          names={outName}
          onClose={() => setSheet("")}
          onSave={(r) => {
            change({ ...routing, rules: editing === null ? [...rules, r] : rules.map((x, i) => (i === editing ? r : x)) });
            setSheet("");
          }}
          onMove={(by) => {
            if (editing === null) return;
            move(editing, by);
            setEditing(editing + by);
          }}
          onRemove={() => {
            change({ ...routing, rules: rules.filter((_, j) => j !== editing) });
            setSheet("");
          }}
        />
      )}
      {sheet === "default" && (
        <Sheet title={t("everythingElse")} onClose={() => setSheet("")}>
          <Choices
            legend={t("sendTo")}
            value={routing.default || "direct"}
            options={targets}
            names={outName}
            onChange={(v) => {
              change({ ...routing, default: v === "direct" ? "" : v });
              setSheet("");
            }}
          />
        </Sheet>
      )}
    </>
  );
}

function describe(r: Rule): string {
  const parts: string[] = [];
  const add = (list?: string[]) => list?.length && parts.push(list.join(", "));
  add(r.domain_suffix);
  add(r.domain);
  add(r.ip);
  add(r.list?.map((l) => "list:" + l));
  add(r.protocol);
  if (r.port?.length) parts.push(`port ${r.port.join(", ")}`);
  if (r.network) parts.push(r.network.toUpperCase());
  return parts.join(", ");
}

function Choices(props: { legend: string; value: string; options: string[]; names: (o: string) => string; onChange: (v: string) => void }) {
  const name = useId();
  return (
    <fieldset className="choices">
      <legend className="visually-hidden">{props.legend}</legend>
      <div className="group">
        {props.options.map((o) => (
          <label key={o} className="item check">
            <input type="radio" name={name} checked={props.value === o} onChange={() => props.onChange(o)} />
            <span dir="auto">{props.names(o)}</span>
          </label>
        ))}
      </div>
    </fieldset>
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
        <div className="segments" role="radiogroup" aria-label={t("proxyType")}>
          {(["socks5", "http"] as const).map((k) => (
            <button key={k} type="button" role="radio" aria-checked={type === k} onClick={() => setType(k)}>
              {k === "socks5" ? "SOCKS5" : "HTTP"}
            </button>
          ))}
        </div>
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
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
      </form>
    </Sheet>
  );
}

function RuleSheet(props: {
  rule?: Rule;
  index: number | null;
  count: number;
  targets: string[];
  names: (o: string) => string;
  onClose: () => void;
  onSave: (r: Rule) => void;
  onMove: (by: number) => void;
  onRemove: () => void;
}) {
  const { t } = useLang();
  const r = props.rule;
  const [outbound, setOutbound] = useState(r?.outbound ?? props.targets.find((x) => x !== "direct" && x !== "block") ?? "block");
  const [domains, setDomains] = useState([...(r?.domain_suffix ?? []), ...(r?.domain ?? [])].join(", "));
  const [ips, setIps] = useState((r?.ip ?? []).join(", "));
  const [lists, setLists] = useState((r?.list ?? []).join(", "));
  const [ports, setPorts] = useState((r?.port ?? []).join(", "));
  const [network, setNetwork] = useState(r?.network ?? "");
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const next: Rule = {
      ...domainsOf(domains),
      ip: split(ips).length ? split(ips) : undefined,
      list: split(lists).length ? split(lists) : undefined,
      port: split(ports).length ? split(ports) : undefined,
      protocol: r?.protocol,
      network: network || undefined,
      outbound,
    };
    if (!next.domain && !next.domain_suffix && !next.ip && !next.list && !next.port && !next.network && !next.protocol) return setError(t("ruleEmpty"));
    props.onSave(next);
  };
  const editing = props.index !== null;
  return (
    <Sheet title={editing ? t("editRule") : t("addRule")} onClose={props.onClose}>
      <form className="form" onSubmit={submit}>
        <Field label={t("ruleDomains")} hint={t("ruleDomainsHelp")} value={domains} onChange={setDomains} dir="ltr" multiline placeholder="openai.com, geosite:netflix" />
        <Field label={t("ruleIps")} hint={t("ruleIpsHelp")} value={ips} onChange={setIps} dir="ltr" placeholder="1.2.3.0/24, geoip:ir" />
        <div className="pair">
          <Field label={t("ruleLists")} value={lists} onChange={setLists} dir="ltr" placeholder="ir, private" />
          <Field label={t("rulePorts")} value={ports} onChange={setPorts} dir="ltr" placeholder="443, 8000-8100" />
        </div>
        <div className="field">
          <span className="label">{t("ruleNetwork")}</span>
          <div className="segments" role="radiogroup" aria-label={t("ruleNetwork")}>
            {(["", "tcp", "udp"] as const).map((k) => (
              <button key={k} type="button" role="radio" aria-checked={network === k} onClick={() => setNetwork(k)}>
                {k === "" ? t("both") : k.toUpperCase()}
              </button>
            ))}
          </div>
        </div>
        <Choices legend={t("sendTo")} value={outbound} options={props.targets} names={props.names} onChange={setOutbound} />
        <ErrorLine text={error} />
        <div className="row">
          <button className="primary" type="submit">
            {editing ? t("save") : t("add")}
          </button>
          <button type="button" className="ghost" onClick={props.onClose}>
            {t("cancel")}
          </button>
        </div>
        {editing && (
          <div className="row">
            <button type="button" className="outline" disabled={props.index === 0} onClick={() => props.onMove(-1)}>
              {t("moveUp")}
            </button>
            <button type="button" className="outline" disabled={props.index === props.count - 1} onClick={() => props.onMove(1)}>
              {t("moveDown")}
            </button>
            <button type="button" className="danger" onClick={() => setRemoving(true)}>
              {t("removeRule")}
            </button>
          </div>
        )}
        {removing && <Confirm danger yes={t("remove")} text={t("removeRuleConfirm")} onNo={() => setRemoving(false)} onYes={props.onRemove} />}
      </form>
    </Sheet>
  );
}
