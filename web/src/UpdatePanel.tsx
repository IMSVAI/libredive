// Adapted from imrs-base's UpdatePanel for the local Windows installer.
import { useEffect, useState } from "react";
import { api, errorText } from "./api";
import { Spinner } from "./ui";

type Channel = "stable" | "nightly";
type Status = {
  current: string; latest: string; updateChannel: Channel;
  available: boolean; busy: boolean; error: string; checkedAt: string;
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

  async function run(action: "check" | "channel" | "apply", updateChannel?: Channel) {
    setBusy(action);
    setError("");
    try {
      const next = await api<Status>("/updates/" + action, {updateChannel});
      setStatus(next);
      setBusy(action === "apply" && !next.error ? "restart" : "");
    } catch (e) {
      setError(errorText(e, "Update failed"));
      setBusy("load");
    }
  }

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
      <div className="form-actions wide">
        <button disabled={locked} onClick={() => void run("check")}>
          {busy === "check" ? <Spinner compact label="Checking…" /> : "Check now"}
        </button>
        {status?.available && (
          <button className="primary" disabled={locked} onClick={() => void run("apply")}>
            {busy === "apply" ? <Spinner compact label="Downloading…" /> : "Install and restart"}
          </button>
        )}
      </div>
    </>
  );
}
