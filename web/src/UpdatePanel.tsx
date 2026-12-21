// Adapted from imrs-base's UpdatePanel for the local Windows installer.
// On a Mac the same panel checks for a newer release and opens its page.
import { useEffect, useState } from "react";
import { api, errorText } from "./api";
import { Spinner } from "./ui";

type Channel = "stable" | "nightly";
type Status = {
  current: string; latest: string; updateChannel: Channel;
  available: boolean; busy: boolean; error: string; checkedAt: string;
  // The Mac app only checks GitHub Releases and opens the download page.
  platform?: "darwin"; autoCheck?: boolean;
};

export default function UpdatePanel() {
  const [status, setStatus] = useState<Status>();
  const [busy, setBusy] = useState("load");
  const [error, setError] = useState("");

  useEffect(() => {
    if (busy !== "load" && (busy || !status?.busy)) return;
    let live = true;
    const timer = setTimeout(() => {
      api<Status>("/updates").then(next => {
        if (live) setStatus(next);
      }).catch(e => {
        if (live) {
          setStatus(undefined);
          setError(errorText(e, "Could not read update status"));
        }
      }).finally(() => { if (live) setBusy(""); });
    }, busy === "load" ? 0 : 1500);
    return () => { live = false; clearTimeout(timer); };
  }, [busy, status]);

  async function run(action: "check" | "channel" | "apply" | "auto", updateChannel?: Channel, autoCheck?: boolean) {
    setBusy(action);
    setError("");
    try {
      const next = await api<Status>("/updates/" + action, {updateChannel, autoCheck});
      setStatus(next);
      setBusy(action === "apply" && !next.error && !mac ? "restart" : "");
    } catch (e) {
      setError(errorText(e, "Update failed"));
      setBusy("load");
    }
  }

  const mac = status?.platform === "darwin";
  if (busy === "load") return <Spinner label="Loading update status…" />;
  const locked = !!busy || !!status?.busy;
  const channel = status?.updateChannel || "stable";
  return (
    <>
      <div className="setting-row">
        <span>Channel</span>
        <span>
          <select
            aria-label="Update channel"
            value={channel}
            disabled={locked || !status}
            onChange={(event) => void run("channel", event.target.value as Channel)}
          >
            <option value="stable">Stable</option>
            <option value="nightly">Nightly</option>
          </select>
          {busy === "channel" && <Spinner compact label="Switching…" />}
        </span>
      </div>
      <div className="setting-row">
        <span>Libredive</span>
        <span><code>{status?.current || "—"}</code>
          {status?.available && <> → <code>{status.latest}</code></>}
        </span>
      </div>
      <div className="setting-row" role="status">
        <span>Status</span>
        {busy === "restart" ? <Spinner compact label="Restarting…" /> :
         error || status?.error ? <span className="bad-text">{error || status?.error}</span> :
         status?.busy ? <Spinner compact label="Updating…" /> :
         status?.available ? <strong className="ok-text">Update available</strong> :
         status?.checkedAt ? <span>Up to date</span> : <span>Not checked yet</span>}
      </div>
      {status?.checkedAt && <div className="setting-copy">Last checked {new Date(status.checkedAt).toLocaleString()}</div>}
      {mac && <div className="setting-row">
        <span>Check automatically</span>
        <label>
          <input type="checkbox" checked={!!status?.autoCheck} disabled={locked}
            onChange={(event) => void run("auto", undefined, event.target.checked)} />{" "}
          Once a day
        </label>
      </div>}
      <div className="form-actions wide">
        <button disabled={locked} onClick={() => void run("check")}>
          {busy === "check" ? <Spinner compact label="Checking…" /> : "Check now"}
        </button>
        {status?.available && (
          <button className="primary" disabled={locked} onClick={() => void run("apply")}>
            {mac ? "Open download page" : busy === "apply" ? <Spinner compact label="Downloading…" /> : "Install and restart"}
          </button>
        )}
      </div>
    </>
  );
}

/** On a Mac, a notice above the conversation when a newer release is out:
 * Download opens its page; Later hides it until the next version. */
export function MacUpdateNotice() {
  const [status, setStatus] = useState<Status>();
  const [hidden, setHidden] = useState(() => localStorage.getItem("libredive.update.later") || "");
  useEffect(() => {
    const load = () => api<Status>("/updates").then(setStatus).catch(() => {});
    load();
    // The app checks GitHub by itself once a day; read its result again now and then.
    const timer = setInterval(load, 30 * 60 * 1000);
    return () => clearInterval(timer);
  }, []);
  if (status?.platform !== "darwin" || !status.available || !status.latest || hidden === status.latest) return null;
  const later = () => { localStorage.setItem("libredive.update.later", status.latest); setHidden(status.latest); };
  return <div className="error" role="status">
    <span>Libredive {status.latest} is available. </span>
    <button onClick={() => void api<Status>("/updates/apply", {}).then(setStatus).catch(() => {})}>Download</button>{" "}
    <button onClick={later}>Later</button>
  </div>;
}
