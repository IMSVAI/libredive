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
  // Agents, then (on a Mac) the macOS permissions, then speech: one per page.
  const [step,setStep]=useState<"agents"|"permissions"|"speech">("agents");
  // Only the Mac app serves /api/permissions; elsewhere the step is skipped.
  const [mac,setMac]=useState(false);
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
    api("/permissions").then(()=>{ if (!cancelled) setMac(true); }).catch(()=>{});
    return () => { cancelled = true; };
  }, []);

  async function finish() {
    if (!ready || busy) return;
    setBusy(true);
    setError("");
    try {
      setSetup(await api<Setup>("/onboarding/finish", {preferred:ready,skipGeneral:!channelsEnabled}, "POST"));
    } catch (failure) {
      setStep("agents");
      setReady("");
      setAgentRefresh(current => current + 1);
      setError(errorText(failure, "Could not finish setup"));
    } finally {
      setBusy(false);
    }
  }

  const steps:[typeof step,string][]=[["agents","Agents"],...(mac?[["permissions","Permissions"] as [typeof step,string]]:[]),["speech","Speech"]];
  if (!setup) return <main className="center"><Spinner label="Checking agents…" /></main>;
  if (setup.completed) return children(setup.ready,setup.general);

  return (
    <main className="onboarding">
      <section className="onboarding-card" aria-labelledby="onboarding-title">
        <div className="onboarding-brand">
          <img src="/libredive.svg" width="40" height="40" alt="" />
          <span>libredive</span>
        </div>
        <Progress steps={steps} current={step} />
        {step==="speech" ? <>
          <h1 id="onboarding-title">Speech recognition</h1>
          <p className="onboarding-intro"><strong>GPT Live Transcribe</strong> offers much better accuracy and speed than the local model. It requires an OpenAI API key.</p>
          <SpeechProvider setup={{busy,finish,back:()=>{
            if (mac) { setStep("permissions"); return; }
            setReady(""); setStep("agents");
          }}}/>
        </> : step==="permissions" ? <>
          <h1 id="onboarding-title">Allow Libredive on this Mac</h1>
          <p className="onboarding-intro">To see the screen and use the mouse and keyboard for you, Libredive needs these macOS permissions. You can also turn them on later in Settings › General.</p>
          <MacPermissionsCard />
          <div className="onboarding-actions">
            <button onClick={()=>{setReady("");setStep("agents")}}>Back</button>
            <button className="primary" onClick={()=>{setError("");setStep("speech")}}>Next</button>
          </div>
        </> : <>
          <h1 id="onboarding-title">Install and connect agents</h1>
          <p className="onboarding-intro">Set up at least one agent to continue. Install OpenCode to use it without signing in. For other agents, install and sign in.</p>
          <div className="settings-card">
            <AgentLoginPanel refresh={agentRefresh} onReady={setReady} />
          </div>
          <div className="onboarding-actions">
            <button className="primary" disabled={busy || !ready} onClick={()=>{setError("");setStep(mac?"permissions":"speech")}}>Next</button>
          </div>
        </>}
        {error && <div className="error" role="alert">{error}</div>}
      </section>
    </main>
  );
}

/** Which page of setup this is: numbered steps, the current one marked. */
function Progress({steps,current}:{steps:[string,string][];current:string}){
  const at=steps.findIndex(([id])=>id===current);
  return <ol className="onboarding-progress" style={{gridTemplateColumns:`repeat(${steps.length}, minmax(0, 1fr))`}} aria-label="Setup steps">
    {steps.map(([id,label],i)=><li key={id} aria-current={i===at?"step":undefined} data-complete={i<at?"":undefined}>
      <span>{i+1}</span>{label}
    </li>)}
  </ol>;
}
