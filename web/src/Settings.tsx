import SpeechProvider from "./SpeechProvider";
import UpdatePanel from "./UpdatePanel";
import {useState,useRef,useCallback,useEffect} from "react";
import {api,request,errorText,AGENT_LOGINS,agentLoginLabel,pasteText,type AgentAccount,type AgentLogin,type AgentLoginImage} from "./api";
import AgentInstallButton from "./AgentInstall";
import {Spinner,themes} from "./ui";
import {parseUsageReset} from "./usageReset";
import type {Appearance} from "./appearance";
export const SETTINGS_TABS = [
  ["general", "General", "fa-cog"],
  ["preferences", "Preferences", "fa-paint-brush"],
  ["harness", "AI Harness", "fa-cubes"],
  ["speech", "Speech", "fa-microphone"],
  ["usage", "Usage", "fa-tachometer"],
] as const;
export default function Settings({onClose,live,appearance,initialTab}:{initialTab:"general"|"harness";appearance:Appearance;onClose:()=>void;live:boolean}) {
  const [topTab,setTab]=useState<string>(initialTab);
  const openTab=useRef<HTMLButtonElement>(null);
  useEffect(()=>{
    openTab.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [topTab]);
  return (
    <section className="settings-screen" aria-label="Settings">
      <div className="settings-toolbar">
        <button className="icon" onClick={onClose} aria-label="Back">
          <i className="fa fa-arrow-left" aria-hidden="true" />
        </button>
        <h1>Settings</h1>
      </div>
      <nav className="settings-tabs" role="tablist" aria-label="Settings">
        {SETTINGS_TABS.map(([key, label, icon]) => (
          <button
            key={key}
            ref={topTab === key ? openTab : undefined}
            role="tab"
            aria-label={label}
            aria-selected={topTab === key}
            className={topTab === key ? "selected" : ""}
            onClick={() => setTab(key)}
          >
            <i className={`fa ${icon}`} aria-hidden="true" />
            <span>{label}</span>
          </button>
        ))}
      </nav>
      <div className="settings-content">
        {topTab==="general" ? <GeneralPanel live={live}/> : topTab==="preferences" ? <PreferencesPanel appearance={appearance}/> :
          topTab==="speech" ? <SpeechProvider><WhisperModels /></SpeechProvider> :
          topTab==="usage" ? <UsagePanel/> : <AgentSettingsPanel/>}
      </div>
    </section>
  );
}
function GeneralPanel({live}:{live:boolean}){
  const [health, setHealth] = useState<{ paddock: string } | null>(
    null,
  );
  useEffect(() => {
    api<{ paddock: string }>("/health")
      .then(setHealth)
      .catch(() => setHealth({ paddock: "unknown" }));
  }, []);
  return (
    <>
      <h2>Updates</h2>
      <div className="settings-card"><UpdatePanel /></div>
      <h2>Daemon</h2>
      <div className="settings-card">
        <div className={health && health.paddock !== "ok" ? "setting-row has-detail" : "setting-row"}>
          <span>Agent manager</span>
          {health ? (
            <strong className={health.paddock === "ok" ? "ok-text" : "bad-text"}>
              {health.paddock === "ok" ? "running" : "not responding"}
            </strong>
          ) : (
            <Spinner compact />
          )}
        </div>
        {health && health.paddock !== "ok" && <div className="setting-detail">{health.paddock}</div>}
        <div className="setting-row">
          <span>Live updates</span>
          <strong className={live ? "ok-text" : "bad-text"}>
            {live ? "connected" : "reconnecting"}
          </strong>
        </div>
      </div>
    </>
  );
}
function PreferencesPanel({appearance}:{appearance:Appearance}){
  const {theme,save,saving,error}=appearance;
  return (
    <>
      <h2>Preferences</h2>
      <h3 className="preferences-group">Appearance</h3>
      {error && <div className="error" role="alert">{error}</div>}
      <div className="settings-card">
        <div className="theme-grid">
          {themes.map(([id, name, tone]) => (
            <button
              key={id}
              className={`theme-choice ${theme === id ? "selected" : ""}`}
              aria-pressed={theme === id}
              disabled={saving}
              onClick={() => void save(id)}
            >
              <span className={`theme-swatch theme-${id}`}>
                <i />
                <i />
                <i />
              </span>
              <strong>{name}</strong>
              <small>{tone}</small>
              {theme === id && <i className="fa fa-check" />}
            </button>
          ))}
        </div>
      </div>

    </>
  );
}

type WhisperModel = {
  id:string; label:string; sizeBytes:number; ramBytes:number; installed:boolean;
  downloading?:boolean; downloadedBytes?:number; error?:string;
};
type WhisperList = {models:WhisperModel[];active:string;recommended:string;reason?:string};
const modelsPath = "/settings/whisper/models";

function WhisperModels() {
  const [list,setList] = useState<WhisperList>();
  const [error,setError] = useState("");
  const [busy,setBusy] = useState(false);
  const [revision,refresh] = useState(0);
  useEffect(()=>{
    if (busy) return;
    const controller = new AbortController();
    let timer = 0;
    async function load() {
      try {
        const response = await request(modelsPath,undefined,controller.signal);
        const data:WhisperList = await response.json();
        if (controller.signal.aborted) return;
        setList(data);
        if (data.models.some(m=>m.downloading)) timer=window.setTimeout(load,750);
      } catch(e) {
        if (!controller.signal.aborted) setError(errorText(e,"Unable to update Whisper models."));
      }
    }
    void load();
    return ()=>{controller.abort();clearTimeout(timer)};
  },[revision,busy]);
  async function change(m:WhisperModel,action:string) {
    if (!action && !confirm("Delete "+m.label+" from this PC?")) return;
    setBusy(true);setError("");
    try {
      await request(modelsPath+"/"+encodeURIComponent(m.id)+(action?"/"+action:""),undefined,undefined,action?"POST":"DELETE");
    } catch(e) {setError(errorText(e,"Unable to update Whisper models."))}
    finally {setBusy(false);refresh(n=>n+1)}
  }
  return <>
    <h3 className="preferences-group">Voice input · Whisper</h3>
    <div className="settings-card">
      <div className="setting-copy">Choose a local model to enable the microphone. {list?.reason}</div>
      {error && <div className="error" role="alert">{error} <button className="quiet" onClick={()=>{setError("");refresh(n=>n+1)}}>Retry</button></div>}
      {!list && !error && <Spinner label="Loading models…" />}
      {list?.models.map(m=>{
        const percent = Math.min(100,Math.floor((m.downloadedBytes||0)*100/Math.max(1,m.sizeBytes)));
        return <div className="setting-row whisper-model" key={m.id}>
          <div><strong>{m.label}{list.recommended===m.id && " (추천)"}</strong>
            <small>{Math.round(m.sizeBytes/1e6)} MB · {+(m.ramBytes/2**30).toFixed(1)} GB RAM</small>
            {m.error && <div className="error">{m.error}</div>}
          </div>
          {m.downloading ? <span><progress aria-label={m.label} max={100} value={percent}/> {percent}%</span> :
           m.installed ? <span>
             {list.active===m.id ? <strong className="ok-text">Active</strong> :
              <button className="quiet" disabled={busy} onClick={()=>void change(m,"select")}>Use model</button>}
             <button className="quiet" disabled={busy} onClick={()=>void change(m,"")}>Delete</button>
           </span> : <button className="quiet" disabled={busy} onClick={()=>void change(m,"download")}>Download</button>}
        </div>
      })}
    </div>
  </>;
}
function AgentSettingsPanel() {
  return (
    <>
      <h2>AI Harness</h2>
      <div className="settings-card">
        <AgentLoginPanel showUpdates />
      </div>
    </>
  );
}

// AgentLoginPanel signs Codex and Claude Code back in when their login has
// lapsed. The daemon runs each agent's own login command as this account:
// Codex shows a device code to enter at OpenAI, and Claude Code waits for the
// code Anthropic's page shows after sign-in, which is pasted back here.
export function AgentLoginPanel({ refresh = 0, showUpdates = false, onReady }: { refresh?: number; showUpdates?: boolean; onReady?: (ready: string) => void } = {}) {
  const previousReady = useRef<string[]>([]);
  const preferred = useRef("");
  const [accounts, setAccounts] = useState<Record<AgentLoginImage, AgentAccount> | null>(null);
  const [logins, setLogins] = useState<Partial<Record<AgentLoginImage, AgentLogin>>>({});
  const [codes, setCodes] = useState<Partial<Record<AgentLoginImage, string>>>({});
  const [busy, setBusy] = useState<AgentLoginImage | "">("");
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    const next = await api<Record<AgentLoginImage, AgentAccount>>("/settings/agent-logins");
    setAccounts(next);
    const ready = AGENT_LOGINS.filter(image=>next[image]?.ready);
    const added = ready.find(image=>!previousReady.current.includes(image));
    preferred.current = added || ready.find(image=>image===preferred.current) || ready[0] || "";
    previousReady.current = ready;
    onReady?.(preferred.current);
    // A finished attempt is reported once. A success is dropped; a failure
    // stays on screen until the next attempt.
    setLogins((current) => {
      const merged = { ...current };
      for (const image of AGENT_LOGINS) {
        const reported = next[image]?.login;
        if (reported) merged[image] = reported;
        // A failed "sign in again" stays on screen though the old login still works.
        if (next[image]?.loggedIn && merged[image]?.state === "done") delete merged[image];
        if (reported?.state === "done") delete merged[image];
      }
      return merged;
    });
  }, [onReady]);
  useEffect(() => {
    load().catch((e) => setError(errorText(e, "Could not check agent sign-in")));
  }, [load, refresh]);
  const waiting = AGENT_LOGINS.some((image) => logins[image]?.state === "pending");
  // The sign-in finishes on the provider's page, so this learns of it by asking.
  useEffect(() => {
    if (!waiting) return;
    const timer = window.setInterval(() => load().catch(() => {}), 3000);
    return () => window.clearInterval(timer);
  }, [waiting, load]);
  async function run(image: AgentLoginImage, action: () => Promise<void>) {
    setBusy(image);
    setError("");
    try {
      await action();
    } catch (e) {
      setError(errorText(e, "Could not sign in"));
    } finally {
      setBusy("");
    }
  }
  function start(image: AgentLoginImage) {
    // codex login drops the saved login the moment it starts, so a cancelled
    // or abandoned "sign in again" leaves Codex signed out.
    if (
      image === "codex" &&
      accounts?.codex?.loggedIn &&
      !confirm(
        "Signing Codex in again signs it out right away. It stays signed out until you finish the new sign-in. Continue?",
      )
    )
      return;
    return run(image, async () => {
      const login = await api<AgentLogin>(`/settings/agent-logins/${image}`, undefined, "POST");
      setLogins((current) => ({ ...current, [image]: login }));
      setCodes((current) => ({ ...current, [image]: "" }));
      if (login.state === "done") await load();
    });
  }
  function cancel(image: AgentLoginImage) {
    return run(image, async () => {
      await request(`/settings/agent-logins/${image}`, undefined, undefined, "DELETE");
      setCodes((current) => ({ ...current, [image]: "" }));
      setLogins((current) => {
        const next = { ...current };
        delete next[image];
        return next;
      });
      await load();
    });
  }
  function paste(image: AgentLoginImage) {
    return run(image, async () => {
      await request(`/settings/agent-logins/${image}/code`, { code: (codes[image] || "").trim() });
      setCodes((current) => ({ ...current, [image]: "" }));
      await new Promise((resolve) => window.setTimeout(resolve, 1500));
      await load();
    });
  }
  if (!accounts) {
    const retry = () => {
      setError("");
      void load().catch(e => setError(errorText(e, "Could not check agent sign-in")));
    };
    return <div className="setting-copy">
      {error ? <>{error} <button onClick={retry}>Retry</button></> : <Spinner label="Checking agent sign-in…" />}
    </div>;
  }
  return (
    <>
      {AGENT_LOGINS.map((image) => {
        const account = accounts[image];
        const login = logins[image];
        const pending = login?.state === "pending";
        return (
          <div className="setting-row setting-row-stacked agent-login" key={image}>
            <div className="agent-login-head">
              <div>
                <strong>{agentLoginLabel[image]}</strong>
                <small>
                  {!account ? "Status unavailable" : !account.installed ? "Not installed"
                    : ["Installed", account.version || account.managedVersion || "Version unavailable",
                      account.noSignIn ? "No sign-in needed" : account.loggedIn ? "Signed in" : "Not signed in"]
                      .filter(Boolean).join(" · ")}
                </small>
                {account?.detail && <small>{account.detail}</small>}
              </div>
              {account?.installed && !account.noSignIn && account.canLogin === true &&
                (pending ? (
                  <button disabled={busy === image} onClick={() => void cancel(image)}>
                    Cancel
                  </button>
                ) : (
                  <button
                    className={account.loggedIn ? "" : "primary"}
                    disabled={busy === image}
                    onClick={() => void start(image)}
                  >
                    {busy === image ? "Starting…" : account.loggedIn ? "Sign in again" : "Sign in"}
                  </button>
                ))}
            </div>
            {account && <AgentInstallButton showUpdates={showUpdates} image={image} account={account} reload={load} />}
            {pending && !login.url && <div className="settings-note">Waiting for the sign-in link…</div>}
            {pending && login.url && !login.pastes && (
              <div className="agent-login-step">
                <span>
                  Open{" "}
                  <a href={login.url} target="_blank" rel="noreferrer">
                    {login.url}
                  </a>{" "}
                  {login.code && "and enter this code"}
                </span>
                {login.code && <code className="agent-login-code">{login.code}</code>}
                <small>
                  This page notices the sign-in by itself.
                  {image === "codex" && " Codex stays signed out until you finish here; Cancel does not bring the old login back."}
                </small>
              </div>
            )}
            {pending && login.url && login.pastes && (
              <div className="agent-login-step">
                <span>
                  <a href={login.url} target="_blank" rel="noreferrer">
                    Open the {agentLoginLabel[image]} sign-in page
                  </a>
                  {pasteText(login, agentLoginLabel[image]).after}
                </span>
                <form
                  className="agent-login-paste"
                  onSubmit={(event) => {
                    event.preventDefault();
                    void paste(image);
                  }}
                >
                  <input
                    value={codes[image] || ""}
                    onChange={(event) =>
                      setCodes((current) => ({ ...current, [image]: event.target.value }))
                    }
                    placeholder={pasteText(login, agentLoginLabel[image]).placeholder}
                    aria-label={pasteText(login, agentLoginLabel[image]).name}
                    autoComplete="off"
                    spellCheck={false}
                  />
                  <button
                    className="primary"
                    type="submit"
                    disabled={busy === image || !(codes[image] || "").trim()}
                  >
                    Submit
                  </button>
                </form>
              </div>
            )}
            {login?.state === "failed" && (
              <div className="settings-error agent-login-failed">
                Sign-in did not finish{login.error ? `: ${login.error}` : "."}
              </div>
            )}
          </div>
        );
      })}
      {error && <div className="settings-error">{error}</div>}
    </>
  );
}

type UsageWindow = { name: string; usedPercent: number; windowMinutes?: number; resetsAt?: number; resets?: string };
type AgentUsage = {
  available: boolean;
  plan?: string;
  windows?: UsageWindow[];
  asOf?: string;
  source?: string;
  note?: string;
};

function resetText(window: UsageWindow, asOf?: string) {
  const at = window.resetsAt === undefined
    ? parseUsageReset(window.resets, asOf)
    : new Date(window.resetsAt * 1000);
  if (at && Number.isFinite(at.getTime())) {
    const hours = Math.round((at.getTime() - Date.now()) / 3600000);
    const when = at.toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", timeZoneName: "short" });
    if (window.resetsAt === undefined || hours <= 0) return `resets ${when}`;
    return hours < 48 ? `resets in ${hours} h · ${when}` : `resets in ${Math.round(hours / 24)} days · ${when}`;
  }
  return window.resets ? `resets ${window.resets}` : "";
}

function UsageCard({ title, usage }: { title: string; usage?: AgentUsage }) {
  if (!usage) return null;
  return (
    <div className="settings-card usage-card">
      <div className="setting-row">
        <strong>{title}</strong>
        {usage.plan && <span className="usage-plan">{usage.plan}</span>}
      </div>
      {usage.available ? (
        (usage.windows || []).map((window) => (
          <div className="usage-window" key={window.name}>
            <div className="usage-line">
              <span>{window.name}</span>
              <strong>{window.usedPercent}% used</strong>
            </div>
            <div
              className={`usage-bar${window.usedPercent >= 90 ? " high" : window.usedPercent >= 70 ? " warn" : ""}`}
              role="meter"
              aria-label={`${title} ${window.name}`}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={window.usedPercent}
            >
              <span style={{ width: `${Math.min(100, Math.max(0, window.usedPercent))}%` }} />
            </div>
            <small>{resetText(window, usage.asOf)}</small>
          </div>
        ))
      ) : (
        <div className="setting-copy">Not known. {usage.note}</div>
      )}
      {(usage.asOf || usage.source) && (
        <div className="setting-copy usage-source">
          {usage.asOf && `As of ${new Date(usage.asOf).toLocaleString()}`}
          {usage.source && ` · from ${usage.source}`}
          {usage.available && usage.note && ` · ${usage.note}`}
        </div>
      )}
    </div>
  );
}

/** How much of their plans this computer's Claude and Codex sign-ins have used. */
function UsagePanel() {
  const [usage, setUsage] = useState<{
    claude?: AgentUsage;
    codex?: AgentUsage;
    antigravity?: AgentUsage;
    grok?: AgentUsage;
  } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const load = useCallback(async (refresh: boolean) => {
    setBusy(true);
    setError("");
    try {
      setUsage(await api<{ claude?: AgentUsage; codex?: AgentUsage; antigravity?: AgentUsage; grok?: AgentUsage }>(`/usage${refresh ? "?refresh=1" : ""}`));
    } catch (e) {
      setError(errorText(e, "Could not read the usage"));
    } finally {
      setBusy(false);
    }
  }, []);
  useEffect(() => {
    void load(false);
  }, [load]);
  return (
    <>
      <h2>Usage</h2>
      <div className="setting-copy usage-intro">
        The plans of the agents signed in on this computer, as their own tools report them. Where an agent has no official way to report its limits, this says so rather than guess.
        <button className="quiet" disabled={busy} onClick={() => void load(true)}>
          <i className={`fa fa-refresh${busy ? " fa-spin" : ""}`} aria-hidden="true" /> Refresh
        </button>
      </div>
      {error && <div className="error">{error}</div>}
      {!usage && !error && (
        <div className="settings-card">
          <div className="setting-copy">
            <Spinner label="Asking Claude Code and Codex…" />
          </div>
        </div>
      )}
      <UsageCard title="Claude Code" usage={usage?.claude} />
      <UsageCard title="Codex" usage={usage?.codex} />
      <UsageCard title="Antigravity" usage={usage?.antigravity} />
      <UsageCard title="Grok Build" usage={usage?.grok} />

    </>
  );
}