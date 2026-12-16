import { channelsEnabled } from "./chat-order";
import {MacPermissionsCard} from "./MacPermissions";
import SpeechProvider from "./SpeechProvider";
import { useEffect, useState, type ReactNode } from "react";
import { api, errorText, type Instance } from "./api";
import { AgentLoginPanel } from "./Settings";
import { Spinner } from "./ui";

type Setup = { general?:Instance; completed: boolean; ready: string[] };

export default function Onboarding({ children }: { children: (ready: string[],general?:Instance) => ReactNode }) {
  const [setup, setSetup] = useState<Setup>();
  const [speech,setSpeech]=useState(false);
  const [ready, setReady] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [agentRefresh, setAgentRefresh] = useState(0);

  useEffect(() => {
    let cancelled = false;
    api<Setup>("/onboarding")
      .then(result => { if (!cancelled) setSetup(result); })
      .catch(failure => {
        if (!cancelled) {
          setSetup({ completed: false, ready: [] });
          setError(errorText(failure, "Could not check setup"));
        }
      });
    return () => { cancelled = true; };
  }, []);

  async function finish() {
    if (!ready || busy) return;
    setBusy(true);
    setError("");
    try {
      setSetup(await api<Setup>("/onboarding/finish", {preferred:ready,skipGeneral:!channelsEnabled}, "POST"));
    } catch (failure) {
      setSpeech(false);
      setReady("");
      setAgentRefresh(current => current + 1);
      setError(errorText(failure, "Could not finish setup"));
    } finally {
      setBusy(false);
    }
  }

  if (!setup) return <main className="center"><Spinner label="Checking agents…" /></main>;
  if (setup.completed) return children(setup.ready,setup.general);

  return (
    <main className="onboarding">
      <section className="onboarding-card" aria-labelledby="onboarding-title">
        <div className="onboarding-brand">
          <img src="/libredive.svg" width="40" height="40" alt="" />
          <span>libredive</span>
        </div>
        {speech ? <>
          <h1 id="onboarding-title">Speech recognition</h1>
          <p className="onboarding-intro"><strong>GPT Live Transcribe</strong> offers much better accuracy and speed than the local model. It requires an OpenAI API key.</p>
          <SpeechProvider setup={{busy,finish,back:()=>{setReady("");setSpeech(false)}}}/>
        </> : <>
          <h1 id="onboarding-title">Install and connect agents</h1>
          <p className="onboarding-intro">Set up at least one agent to continue. Install OpenCode to use it without signing in. For other agents, install and sign in.</p>
          <div className="settings-card">
            <AgentLoginPanel refresh={agentRefresh} onReady={setReady} />
          </div>
          <MacPermissionsCard />
          <div className="onboarding-actions">
            <button className="primary" disabled={busy || !ready} onClick={()=>{setError("");setSpeech(true)}}>Next</button>
          </div>
        </>}
        {error && <div className="error" role="alert">{error}</div>}
      </section>
    </main>
  );
}
