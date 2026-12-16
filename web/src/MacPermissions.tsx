import {useCallback,useEffect,useState} from "react";
import {api,errorText} from "./api";

/** macOS privacy permissions (TCC) the desktop tools need. Only the Mac app
 * serves /api/permissions; elsewhere the hook reports null and nothing shows. */
export type MacPermissions = {platform:"darwin";screenRecording:boolean;accessibility:boolean;inputMonitoring:boolean};
type Kind = "screen-recording"|"accessibility"|"input-monitoring";

const ITEMS: {kind:Kind;key:keyof Omit<MacPermissions,"platform">;label:string;why:string}[] = [
  {kind:"screen-recording",key:"screenRecording",label:"Screen & System Audio Recording",why:"lets the agent see the screen"},
  {kind:"accessibility",key:"accessibility",label:"Accessibility",why:"lets the agent use the mouse and keyboard"},
  {kind:"input-monitoring",key:"inputMonitoring",label:"Input Monitoring",why:"lets you stop the agent by pressing Esc twice"},
];

export function useMacPermissions(){
  const [state,setState]=useState<MacPermissions|null>(null);
  const refresh=useCallback(()=>{
    api<MacPermissions>("/permissions").then(setState).catch(()=>setState(null));
  },[]);
  useEffect(()=>{
    refresh();
    // Granting happens in System Settings; look again when the window comes back.
    window.addEventListener("focus",refresh);
    return ()=>window.removeEventListener("focus",refresh);
  },[refresh]);
  return {state,refresh};
}

export function missingPermissions(p:MacPermissions|null){
  return p ? ITEMS.filter(i=>!p[i.key]) : [];
}

/** A one-line notice above the conversation while a permission is off. */
export function MacPermissionsNotice({onOpen}:{onOpen:()=>void}){
  const {state}=useMacPermissions();
  const missing=missingPermissions(state);
  if(!missing.length)return null;
  return <div className="error" role="status">
    <span>macOS has not allowed Libredive: {missing.map(i=>i.label).join(", ")}. </span>
    <button onClick={onOpen}>Open Settings › General</button>
  </div>;
}

/** Settings > General: each permission, with a button to its System Settings pane. */
export function MacPermissionsCard(){
  const {state,refresh}=useMacPermissions();
  const [error,setError]=useState("");
  if(!state)return null;
  const run=(path:string,body:unknown)=>{
    setError("");
    api(path,body).then(refresh).catch(e=>setError(errorText(e,"Could not ask macOS.")));
  };
  return <>
    <h2>macOS permissions</h2>
    {error && <div className="error" role="alert">{error}</div>}
    <div className="settings-card">
      {ITEMS.map(i=><div className="setting-row" key={i.kind}>
        <span title={i.why}>{i.label}</span>
        {state[i.key]
          ? <strong className="ok-text">allowed</strong>
          : <button onClick={()=>run("/permissions/open",{kind:i.kind})}>Open System Settings</button>}
      </div>)}
      {missingPermissions(state).length>0 && <div className="setting-detail">
        Turn on Libredive in each pane, then quit and reopen Libredive: macOS applies Screen Recording and
        Input Monitoring only after a restart. Permissions belong to this app (kr.co.imsvai.libredive);
        ones given to an earlier build with another ID must be given again.
      </div>}
      {missingPermissions(state).length>0 && <div className="form-actions">
        <button onClick={()=>run("/permissions/request",{})}>Ask macOS</button>
      </div>}
    </div>
  </>;
}
