import {useEffect,useState} from "react";
import {request,errorText} from "./api";

type WhisperModel = {
  id:string; label:string; sizeBytes:number; ramBytes:number; installed:boolean;
  downloading?:boolean; downloadedBytes?:number; error?:string;
};
type WhisperList = {models:WhisperModel[];active:string;recommended:string;reason?:string};
export const modelsPath = "/settings/whisper/models";

export function useWhisperModels(enabled=true) {
  const [list,setList] = useState<WhisperList>();
  const [error,setError] = useState("");
  const [busy,setBusy] = useState(false);
  const [revision,refresh] = useState(0);
  useEffect(()=>{
    if (!enabled || busy) return;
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
  },[revision,busy,enabled]);
  async function change(m:WhisperModel,action:string) {
    if (!action && !confirm("Delete "+m.label+" from this PC?")) return;
    setBusy(true);setError("");
    try {
      await request(modelsPath+"/"+encodeURIComponent(m.id)+(action?"/"+action:""),undefined,undefined,action?"POST":"DELETE");
    } catch(e) {setError(errorText(e,"Unable to update Whisper models."))}
    finally {setBusy(false);refresh(n=>n+1)}
  }
  return {list,error,busy,change,retry:()=>{setError("");refresh(n=>n+1)}};
}
