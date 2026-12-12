// SPDX-License-Identifier: AGPL-3.0-or-later
// The panel's API, as the page uses it. The panel passes what is about
// users on to each server, and never gives the page a server's token.

export interface Inbound {
  type: string;
  listen: string;
  name?: string;
  zone?: string;
  n?: number;
  state?: string;
  error?: string;
}

// A way in, as the server shows it: no secrets. State is "serving",
// "failed" (error says why) or "off".
export interface Way {
  n: number;
  type: string;
  listen: string;
  sockets: string[];
  port: number;
  reach?: string;
  name?: string;
  zone?: string;
  host?: string;
  target?: string;
  disabled: boolean;
  state?: "serving" | "failed" | "off" | "";
  error?: string;
  address?: string;
  server_names?: string[];
  path?: string;
  mode?: string;
  decoy?: string;
  fingerprint?: string;
  forms?: string[];
  resolvers?: string[];
  record?: string;
  stealth?: boolean;
  ports?: string;
  obfs?: boolean;
  ssh_user?: string;
  banner?: string;
  certificate?: string;
}

export interface NewWay {
  type: string;
  port?: number;
  target?: string;
  ssh_user?: string;
  host?: string;
  zone?: string;
  ports?: string;
  obfs?: boolean;
}

export interface WayChange {
  port?: number;
  disabled?: boolean;
  address?: string;
  name?: string;
  host?: string;
  path?: string;
  mode?: string;
  target?: string;
  server_names?: string[];
  decoy?: string;
  fingerprint?: string;
  forms?: string[];
  zone?: string;
  resolvers?: string[];
  record?: string;
  stealth?: boolean;
  ports?: string;
  obfs?: boolean;
  ssh_user?: string;
  banner?: string;
  new_secret?: boolean;
}

export interface Status {
  version?: string;
  since?: string;
  public_key: string;
  users: number;
  sessions: number;
  up: number;
  down: number;
  inbounds: Inbound[];
  address?: string;
}

export interface ServerView {
  id: string;
  name: string;
  host: string;
  added: string;
  status?: Status;
  error?: string;
}

export type UserState = "active" | "expired" | "used up" | "disabled";

export interface User {
  name: string;
  quota: number;
  up: number;
  down: number;
  used: number;
  expires?: string;
  expires_at?: string;
  disabled: boolean;
  note?: string;
  sessions: number;
  devices?: number;
  online?: Online[];
  state: UserState;
  link?: string;
}

// A device of a user's that is connected: over which ways, from where.
export interface Online {
  device: string;
  ways: string[];
  from?: string[];
  since: string;
  server?: string;
}

export interface NewUser {
  name: string;
  quota?: string;
  days?: number;
  devices?: number;
  note?: string;
}

export interface UserChange {
  quota?: string;
  expires?: string;
  add_days?: number;
  disabled?: boolean;
  note?: string;
  devices?: number;
  reset?: boolean;
  new_key?: boolean;
}

// A customer: one person on as many servers as they are given, with one
// link, one quota, one end and one number of devices.
export interface Customer {
  id: string;
  name: string;
  quota: number;
  expires?: string;
  expires_at?: string;
  devices?: number;
  disabled?: boolean;
  note?: string;
  servers: string[];
  token: string;
  added: string;
  up: number;
  down: number;
  used: number;
  state: UserState;
  on: { id: string; name: string; used: number; state?: string; error?: string }[];
  online?: Online[];
  page: string;
  pin?: string;
  link?: string;
}

export interface CustomerChange {
  name?: string;
  quota?: string;
  days?: number;
  add_days?: number;
  expires?: string;
  devices?: number;
  disabled?: boolean;
  note?: string;
  servers?: string[];
  reset?: boolean;
  new_key?: boolean;
}

// The machine a server runs on, now.
export interface SystemView {
  time: string;
  cpu: number;
  cores: number;
  load: number[];
  memory: { total: number; used: number };
  swap: { total: number; used: number };
  disk: { total: number; used: number };
  uptime: number;
  net: { sent: number; received: number; send_rate: number; recv_rate: number };
  tcp: number;
  udp: number;
  process: { memory: number; goroutines: number; uptime: number };
}

// A server's routing, as Xray's: rules send destinations to an outbound —
// direct, block, or one of the proxies — and the rest go to the default.
export interface Outbound {
  tag: string;
  type: "socks5" | "http";
  servers: string[];
  username?: string;
  password?: string;
}

export interface Rule {
  domain?: string[];
  domain_suffix?: string[];
  ip?: string[];
  list?: string[];
  port?: string[];
  network?: string;
  protocol?: string[];
  outbound: string;
}

export interface Routing {
  rules?: Rule[];
  default?: string;
  domain_strategy?: string;
  lists?: Record<string, string>;
  outbounds?: Outbound[];
}

// A plan a new customer starts with: a quota in bytes (0, none), days (0,
// no end) and devices at once (0, any number).
export interface Plan {
  quota: number;
  days: number;
  devices: number;
}

export interface Me {
  name: string;
  version: string;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public wait = 0,
    public fromServer = false,
  ) {
    super(message);
  }
}

// signedOut is told when the panel says the page is not signed in.
let signedOut: () => void = () => {};
export function onSignedOut(fn: () => void) {
  signedOut = fn;
}

// Paths are relative to the page, which may be under a secret path of its
// own: "api/me" is the API beside the page, wherever that is.
async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { "X-Novra-Panel": "1" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "the panel cannot be reached");
  }
  const text = await resp.text();
  let data: unknown = undefined;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = undefined;
    }
  }
  if (!resp.ok) {
    const e = (data ?? {}) as { error?: string; wait?: number; from?: string };
    if (resp.status === 401 && path !== "api/login" && path !== "api/password") signedOut();
    throw new ApiError(resp.status, e.error ?? resp.statusText, e.wait ?? 0, e.from === "server");
  }
  return data as T;
}

const enc = encodeURIComponent;

export const api = {
  me: () => call<Me>("GET", "api/me"),
  login: (name: string, password: string) => call<Me>("POST", "api/login", { name, password }),
  logout: () => call<void>("POST", "api/logout"),
  password: (old: string, next: string) => call<void>("POST", "api/password", { old, new: next }),

  servers: () => call<ServerView[]>("GET", "api/servers"),
  server: (id: string) => call<ServerView>("GET", `api/servers/${enc(id)}`),
  addServer: (line: string, name: string) => call<ServerView>("POST", "api/servers", { line, name }),
  renameServer: (id: string, name: string) => call<ServerView>("PATCH", `api/servers/${enc(id)}`, { name }),
  newLine: (id: string, line: string) => call<ServerView>("PATCH", `api/servers/${enc(id)}`, { line }),
  removeServer: (id: string) => call<void>("DELETE", `api/servers/${enc(id)}`),

  users: (id: string) => call<User[]>("GET", `api/servers/${enc(id)}/users`),
  user: (id: string, name: string) => call<User>("GET", `api/servers/${enc(id)}/users/${enc(name)}`),
  addUser: (id: string, u: NewUser) => call<User>("POST", `api/servers/${enc(id)}/users`, u),
  changeUser: (id: string, name: string, c: UserChange) =>
    call<User>("PATCH", `api/servers/${enc(id)}/users/${enc(name)}`, c),
  removeUser: (id: string, name: string) => call<void>("DELETE", `api/servers/${enc(id)}/users/${enc(name)}`),

  ways: (id: string) => call<Way[]>("GET", `api/servers/${enc(id)}/inbounds`),
  addWay: (id: string, w: NewWay) => call<Way>("POST", `api/servers/${enc(id)}/inbounds`, w),
  changeWay: (id: string, n: number, c: WayChange) => call<Way>("PATCH", `api/servers/${enc(id)}/inbounds/${n}`, c),
  removeWay: (id: string, n: number) => call<void>("DELETE", `api/servers/${enc(id)}/inbounds/${n}`),
  setAddress: (id: string, address: string, ways: boolean) => call<Status>("PUT", `api/servers/${enc(id)}/address`, { address, ways }),
  system: (id: string) => call<SystemView>("GET", `api/servers/${enc(id)}/system`),

  customers: () => call<Customer[]>("GET", "api/customers"),
  customer: (id: string) => call<Customer>("GET", `api/customers/${enc(id)}`),
  addCustomer: (c: CustomerChange) => call<Customer>("POST", "api/customers", c),
  changeCustomer: (id: string, c: CustomerChange) => call<Customer>("PATCH", `api/customers/${enc(id)}`, c),
  removeCustomer: (id: string) => call<void>("DELETE", `api/customers/${enc(id)}`),

  routing: (id: string) => call<Routing>("GET", `api/servers/${enc(id)}/routing`),
  setRouting: (id: string, r: Routing) => call<Routing>("PUT", `api/servers/${enc(id)}/routing`, r),

  newJoin: () => call<JoinView>("POST", "api/join"),
  join: (token: string) => call<JoinView>("GET", `api/join/${enc(token)}`),
  checkWays: (id: string) => call<CheckView>("POST", `api/servers/${enc(id)}/check`),
  adopt: (id: string) => call<AdoptView>("POST", `api/servers/${enc(id)}/adopt`),
  updates: () => call<UpdatesView>("GET", "api/updates"),
  askUpdate: (target: string) => call<UpdatesView>("POST", "api/updates", { target }),
  restore: (backup: unknown) => call<{ servers: number; customers: number }>("POST", "api/restore", backup),
  plans: () => call<Plan[]>("GET", "api/plans"),
  setPlans: (plans: Plan[]) => call<Plan[]>("PUT", "api/plans", plans),
};

// The panel's own user on each server, for trying its ways: no customer.
export const checkUser = "panel-check";

export interface JoinView {
  token: string;
  path: string;
  pin?: string;
  expires: string;
  server?: string;
  name?: string;
  error?: string;
}

export interface WayCheck {
  index: number;
  kind: string;
  form?: string;
  stages: string;
  server?: string;
  ok: boolean;
  ms?: number;
  out: boolean;
  reason?: string;
  error?: string;
  port?: string;
  proto?: string;
  problem?: string;
  detail?: string;
}

export interface CheckView {
  ways: WayCheck[];
  local?: boolean;
  at: string;
}

export interface AdoptView {
  adopted: string[];
  skipped?: Record<string, string>;
}

export interface UpdateResult {
  at: string;
  ok: boolean;
  version?: string;
  log?: string;
}

export interface UpdateOf {
  id?: string;
  name?: string;
  version?: string;
  latest?: string;
  newer: boolean;
  can: boolean;
  asked?: string;
  last?: UpdateResult;
  error?: string;
}

export interface UpdatesView {
  panel: UpdateOf;
  servers: UpdateOf[];
}
