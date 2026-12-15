import {useState,useRef,useCallback,useEffect} from "react";
import {api,errorText,imageLabel} from "./api";
import {Spinner,themes} from "./ui";
import {parseUsageReset} from "./usageReset";
import type {Appearance} from "./appearance";
export const SETTINGS_TABS = [
  ["general", "General", "fa-cog"],
  ["preferences", "Preferences", "fa-paint-brush"],
  ["opencode", "Agents", "fa-cubes"],
  ["usage", "Usage", "fa-tachometer"],
] as const;
export default function Settings({onClose,live,images,appearance}:{appearance:Appearance;onClose:()=>void;live:boolean;images:string[]}) {
  const [topTab,setTab]=useState<string>("general");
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
          topTab==="usage" ? <UsagePanel/> : <AgentSettingsPanel images={images}/>}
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
function AgentSettingsPanel({images}:{images:string[]}){
  return (
    <>
      <h2>Harnesses</h2>
      <div className="settings-card">
        {images.map(image=><div key={image} className="setting-row"><strong>{imageLabel(image)}</strong><span>Supported</span></div>)}
      </div>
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


