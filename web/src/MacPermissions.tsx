import {useCallback,useEffect,useState} from "react";
import {api,errorText} from "./api";

/** macOS privacy permissions (TCC) the desktop tools need. Only the Mac app
 * serves /api/permissions; elsewhere the hook reports null and nothing shows.
 * A permission is true once macOS grants it; pending lists those granted
 * while Libredive was running, which apply after it reopens. */
export type MacPermissions = {platform:"darwin";screenRecording:boolean;accessibility:boolean;inputMonitoring:boolean;
  pending:Kind[];bundle:string;adHoc:boolean};
type Kind = "screen-recording"|"accessibility"|"input-monitoring";
type Key = "screenRecording"|"accessibility"|"inputMonitoring";

const ITEMS: {kind:Kind;key:Key;label:string;why:string}[] = [
  {kind:"screen-recording",key:"screenRecording",label:"Screen & System Audio Recording",why:"lets the agent see the screen"},
  {kind:"accessibility",key:"accessibility",label:"Accessibility",why:"lets the agent use the mouse and keyboard"},
  {kind:"input-monitoring",key:"inputMonitoring",label:"Input Monitoring",why:"lets you stop the agent by pressing Esc twice"},
];

/** The Mac app's native side (window_darwin.go, permhelper_darwin.go). */
function native(method:string,value=""){
  const bridge=(window as Window & {chrome?:{webview?:{postMessage:(s:string)=>void}}}).chrome?.webview;
  if(!bridge)return false;
  bridge.postMessage(JSON.stringify({method,value}));
  return true;
}

export function useMacPermissions(){
  const [state,setState]=useState<MacPermissions|null>(null);
  const refresh=useCallback(()=>{
    api<MacPermissions>("/permissions").then(s=>setState({...s,pending:s.pending||[]})).catch(()=>setState(null));
  },[]);
  useEffect(()=>{
    refresh();
    // Granting happens in System Settings: look again when the window comes
    // back, and every few seconds while something is still off.
    window.addEventListener("focus",refresh);
    return ()=>window.removeEventListener("focus",refresh);
  },[refresh]);
  const waiting=!!state && missingPermissions(state).length>0;
  useEffect(()=>{
    if(!waiting)return;
    const t=setInterval(()=>{if(document.visibilityState==="visible")refresh();},3000);
    return ()=>clearInterval(t);
  },[waiting,refresh]);
  return {state,refresh};
}

export function missingPermissions(p:MacPermissions|null){
  return p ? ITEMS.filter(i=>!p[i.key]) : [];
}

/** A one-line notice above the conversation while a permission is off or
 * waits for Libredive to reopen. */
export function MacPermissionsNotice({onOpen}:{onOpen:()=>void}){
  const {state}=useMacPermissions();
  const missing=missingPermissions(state);
  if(!state || (!missing.length && !state.pending.length))return null;
  return <div className="error" role="status">
    <span>{missing.length
      ? <>macOS has not allowed Libredive: {missing.map(i=>i.label).join(", ")}. </>
      : <>Reopen Libredive to apply the permissions you turned on. </>}</span>
    <button onClick={onOpen}>Open Settings › General</button>
  </div>;
}

/** Settings > General and onboarding: each permission, the way to turn it on
 * (System Settings at its pane, plus Libredive's icon to drag into the list),
 * and reopening Libredive when a grant needs it. */
export function MacPermissionsCard(){
  const {state,refresh}=useMacPermissions();
  const [error,setError]=useState("");
  const missing=missingPermissions(state);
  // Close the drag helper once nothing is missing any more.
  useEffect(()=>{if(state && !missing.length)native("permissionHelper","");},[state,missing.length]);
  if(!state)return null;
  const run=(path:string,body:unknown)=>{
    setError("");
    api(path,body).then(refresh).catch(e=>setError(errorText(e,"Could not ask macOS.")));
  };
  const open=(kind:Kind)=>{
    setError("");
    // The app opens the pane and shows the icon to drag; a browser only the pane.
    if(!native("permissionHelper",kind))run("/permissions/open",{kind});
  };
  return <>
    <h2>macOS permissions</h2>
    {error && <div className="error" role="alert">{error}</div>}
    <div className="settings-card">
      {ITEMS.map(i=><div className="setting-row" key={i.kind}>
        <span title={i.why}>{i.label}</span>
        {!state[i.key]
          ? <button onClick={()=>open(i.kind)}>Open System Settings</button>
          : state.pending.includes(i.kind)
            ? <strong className="bad-text">allowed · reopen Libredive</strong>
            : <strong className="ok-text">allowed</strong>}
      </div>)}
      {missing.length>0 && <div className="setting-detail">
        1. Click Open System Settings. macOS opens Privacy &amp; Security at the right list, and a small
        “Allow Libredive” window shows Libredive’s icon.<br/>
        2. If Libredive is not in the list, drag that icon into the list (or use + and pick Libredive.app).<br/>
        3. Turn Libredive on. This page notices it within a few seconds.<br/>
        4. Reopen Libredive when it asks: macOS applies a permission to a running app only after a restart.<br/>
        Accessibility also covers Input Monitoring: once Libredive may use the keyboard and mouse, it may watch
        for Esc pressed twice too, and that line turns to allowed on its own.
        <br/>Libredive listed twice, or an entry that stays on but does not work? An earlier build left it: select
        it, click −, then add Libredive again as above.
        {state.adHoc && <><br/>This build is signed ad hoc, so each new build is a new app to macOS: after
          updating, turn Libredive off and on again in each list, or remove it with − and drag it in again.</>}
      </div>}
      {(missing.length>0 || state.pending.length>0) && <div className="form-actions">
        {missing.length>0 && <button onClick={()=>run("/permissions/request",{})}>Ask macOS</button>}
        {state.pending.length>0 && <button className="primary" onClick={()=>native("relaunch")}>Reopen Libredive</button>}
      </div>}
    </div>
  </>;
}
