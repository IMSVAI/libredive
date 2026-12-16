import {useEffect,useState} from "react";
import {initialModel} from "./initial-model";
import {modelsPath,useWhisperModels} from "./useWhisperModels";
import {api,request} from "./api";
import {Spinner} from "./ui";

const providers=[
  {value:"local",name:"Local Whisper"},
  {value:"openai-realtime",name:"GPT Live Transcribe"},
];
const path="/settings/whisper/provider";
type Status={provider:"local"|"openai-realtime";configured:boolean};

type Setup={busy:boolean;finish:()=>Promise<void>;back:()=>void};
export default function SpeechProvider({children,setup}:{children?:React.ReactNode;setup?:Setup}){
  const [saved,setSaved]=useState<Status>();
  const [provider,select]=useState<Status["provider"]>("local");
  const [key,setKey]=useState("");
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState("");
  const [refresh,reload]=useState(0);
  const [notice,setNotice]=useState("");

  function load(s:Status){
    setSaved(s);
    select(s.provider);
    setKey("");
  }
  useEffect(()=>{
    let live=true;
    setError("");
    api<Status>(path).then(s=>{if(live)load(s)}).catch(()=>{
      if(live)setError("Could not load speech recognition settings.");
    });
    return ()=>{live=false};
  },[refresh]);

  const cloud=provider==="openai-realtime";
  const configured=saved?.configured;
  const local=useWhisperModels(!!setup&&!!saved&&!cloud);
  const [choice,choose]=useState("");
  const list=local.list;
  const model=list?.models.find(m=>m.id===(choice||initialModel(list.models,list.active)));
  const percent=model?Math.min(100,Math.floor((model.downloadedBytes||0)*100/Math.max(1,model.sizeBytes))):0;
  const locked=busy||!!setup?.busy||local.busy;
  const valid=(!cloud||configured||!!key.trim())&&(provider!==saved?.provider||!!key.trim());
  async function save(clearKey=false){
    if(locked||(!setup&&!clearKey&&!valid))return;
    setBusy(true);setError("");setNotice("");
    try{
      if(setup&&!cloud&&model?.installed&&model.id!==list?.active){
        await request(modelsPath+"/"+encodeURIComponent(model.id)+"/select",undefined,undefined,"POST");
      }
      if(setup&&!valid){await setup.finish();return}
      const next=await api<Status>(path,clearKey?{provider,clearKey:true}:{
        provider,apiKey:cloud&&key.trim()?key.trim():undefined,
      });
      load(next);
      if(setup){await setup.finish();return}
      setNotice(clearKey?"API key removed.":"Settings saved.");
    }catch{
      setError(clearKey?"Could not remove the API key.":"Could not save speech settings. Check your API key and try again.");
    }finally{setBusy(false)}
  }
  return <>
    {!setup&&<h2>Speech recognition</h2>}
    <div className="settings-card">
      {error&&<div role="alert" className="error">{error}</div>}
      {!saved?(error?<button onClick={()=>reload(n=>n+1)}>Retry</button>:<Spinner label="Loading providers…" />):<>
        <div className="setting-row">
          <div><strong>Provider</strong>
            <small>{cloud?"Audio is sent to OpenAI. API charges may apply.":"Transcribe audio on this computer."}</small>
          </div>
          <span>
            <select aria-label="Speech provider" value={provider} disabled={locked}
              onChange={e=>{
                const id=e.target.value;
                if(id==="local"||id==="openai-realtime"){
                  select(id);setKey("");setError("");setNotice("");
                }
              }}>
              {providers.map(p=><option key={p.value} value={p.value}>{p.name}</option>)}
            </select>
          </span>
        </div>
        {cloud&&<div className="setting-row">
          <div><label htmlFor="speech-api-key"><strong>OpenAI API key</strong></label>
            {configured&&<small className="ok-text"> ✓ Saved</small>}
            <small>{configured?"Leave blank to keep the saved key.":"Required for live transcription."}</small>
          </div>
          <div className="agent-login-paste">
            <input id="speech-api-key" type="password" size={32} autoComplete="new-password" spellCheck={false}
              disabled={locked} value={key} onChange={e=>{setKey(e.target.value);setNotice("");setError("")}}
              placeholder={configured?"Replace API key":"Enter API key"} />
          </div>
        </div>}
        {setup&&!cloud&&<>
          {local.error&&<div className="error" role="alert">{local.error} <button onClick={local.retry}>Retry</button></div>}
          {!list&&!local.error&&<Spinner label="Loading models…" />}
          {list&&<div className="setting-row">
            <div><strong>Local model</strong>
              <small>{model?.installed?"Installed":model?.downloading?"Downloading":"Download a model to use voice input."}</small>
            </div>
            <select aria-label="Local model" disabled={locked} value={model?.id??""} onChange={e=>choose(e.target.value)}>
              {list.models.map(m=><option key={m.id} value={m.id}>{m.label} · {Math.round(m.sizeBytes/1e6)} MB{m.installed?" · Installed":""}</option>)}
            </select>
          </div>}
          {model&&!model.installed&&<div className="setting-row">
            <div>{model.error?<div role="alert" className="error">{model.error}</div>:model.label}</div>
            {model.downloading?<span><progress aria-label={model.label} max={100} value={percent}/> {percent}%</span>:
              <button disabled={locked} onClick={()=>void local.change(model,"download")}>Download</button>}
          </div>}
        </>}
        {!setup&&<div className="form-actions wide">
          {notice&&<span className="ok-text" role="status">{notice}</span>}
          {cloud&&configured&&<button disabled={locked} onClick={()=>void save(true)}>Remove saved key</button>}
          <button className="primary" disabled={busy||!valid} onClick={()=>void save()}>
            {busy?<Spinner compact label="Saving…" />:"Save"}
          </button>
        </div>}
      </>}
    </div>
    {setup?<div className="onboarding-actions">
      <button disabled={locked} onClick={setup.back}>Back</button>
      <button disabled={locked} onClick={()=>void setup.finish()}>Skip for now</button>
      <button className="primary" disabled={locked||!saved||(cloud?!configured&&!key.trim():!model?.installed)}
        onClick={()=>void save()}>{busy||setup.busy?<Spinner compact label="Finishing…" />:"Finish setup"}</button>
    </div>:saved&&!cloud&&children}
  </>;
}
