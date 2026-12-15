import { useEffect, useState } from "react";
import { Spinner } from "./ui";
import { request, agentLoginLabel, errorText, type AgentAccount, type AgentInstall, type AgentLoginImage } from "./api";

const STEP_TEXT: Record<AgentInstall["step"] & string, string> = {
  node: "Downloading Node.js…",
  package: "Downloading and installing. This can take a few minutes…",
  download: "Downloading…",
  unpack: "Unpacking…",
  check: "Checking that it runs…",
};

/**
 * The Install button of an agent that is not on this computer, with how the
 * install is going. Settings and the chat's connect card both show this one.
 */
export default function AgentInstallButton({
  image,
  account,
  reload,
  showUpdates = false,
}: {
  showUpdates?: boolean;
  image: AgentLoginImage;
  account: AgentAccount;
  reload: () => Promise<void>;
}) {
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState("");
  const update = showUpdates && account.updateVersion;
  const [requested, setRequested] = useState(update || "");
  const updated = !!requested && requested === account.managedVersion;
  const install = account.install;
  const queued = install?.state === "queued";
  const running = install?.state === "running";
  useEffect(() => {
    if (!running && !queued) return;
    const timer = window.setInterval(() => reload().catch(() => {}), 1500);
    return () => window.clearInterval(timer);
  }, [running, queued, reload]);
  if (!account.canInstall && !running && !queued && !update && !updated) return null;
  async function start() {
    setStarting(true);
    setError("");
    try {
      await request(`/settings/agent-installs/${image}`, undefined, undefined, "POST");
      if (update) setRequested(update);
      await reload();
    } catch (e) {
      setError(errorText(e, "Could not start the install"));
    } finally {
      setStarting(false);
    }
  }
  const percent = install?.percent;
  const step = STEP_TEXT[install?.step || "node"];
  const failed = error || (install?.state === "failed" ? install.error || "It did not finish." : "");
  const action = update ? "Update" : "Install";
  const label = failed ? `Retry ${action.toLowerCase()}` : `${action} ${agentLoginLabel[image]}`;
  if (updated && !running && !queued && !update) {
    return (
      <small role="status">
        Updated to {account.managedVersion}. Running bots keep their current version.
        Stop and start them to use the update.
      </small>
    );
  }
  return (
    <div className="agent-install">
      {update && <small>Update available · {account.managedVersion || account.version} → {update}</small>}
      {queued ? (
        <small className="agent-install-progress" role="status">Queued · installs after the current download.</small>
      ) : running ? (
        <div className="agent-install-progress">
          {percent === undefined ? <Spinner compact label={step} /> : (
            <>
              <small role="status">{step} {percent}%</small>
              <progress max={100} value={percent} aria-label={`Downloading ${agentLoginLabel[image]}`} />
            </>
          )}
        </div>
      ) : (
        <button className="primary" disabled={starting} onClick={() => void start()}>
          {starting ? "Starting…" : label}
        </button>
      )}
      {!running && !queued && !failed && (
        <small>
          {update
            ? `Downloads about ${account.downloadMB ?? 250} MB. Running bots use the update after they stop and resume.`
            : account.needsRuntime
              ? "This installs the libredive-managed harness and its runtime for this account."
              : `Downloads about ${account.downloadMB ?? 250} MB for this account; no administrator is needed.`}
        </small>
      )}
      {!running && failed && (
        <div className="settings-error agent-install-failed" role="alert">
          {update ? "Update failed" : "The install did not finish"}: {failed}
        </div>
      )}
    </div>
  );
}
