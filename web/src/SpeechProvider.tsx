import {useEffect,useState} from "react";
import {api} from "./api";
import {Spinner} from "./ui";

const providers=[
  {value:"local",name:"Local Whisper"},
  {value:"openai-realtime",name:"GPT Live Transcribe"},
];
const path="/settings/whisper/provider";
type Status={provider:"local"|"openai-realtime";configured:boolean};

export default function SpeechProvider({children}:{children:React.ReactNode}){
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
  const valid=(!cloud||configured||!!key.trim())&&(provider!==saved?.provider||!!key.trim());
  async function save(clearKey=false){
    if(busy||(!clearKey&&!valid))return;
    setBusy(true);setError("");setNotice("");
    try{
      const next=await api<Status>(path,clearKey?{provider,clearKey:true}:{
        provider,apiKey:cloud&&key.trim()?key.trim():undefined,
      });
      load(next);
      setNotice(clearKey?"API key removed.":"Settings saved.");
    }catch{
      setError(clearKey?"Could not remove the API key.":"Could not save speech settings. Check your API key and try again.");
    }finally{setBusy(false)}
  }
  return <>
    <h2>Speech recognition</h2>
    <div className="settings-card">
      {error&&<div role="alert" className="error">{error}</div>}
      {!saved?(error?<button onClick={()=>reload(n=>n+1)}>Retry</button>:<Spinner label="Loading providers…" />):<>
        <div className="setting-row">
          <div><strong>Provider</strong>
            <small>{cloud?"Audio is sent to OpenAI. API charges may apply.":"Transcribe audio on this computer."}</small>
          </div>
          <span>
            <select aria-label="Speech provider" value={provider} disabled={busy}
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
              disabled={busy} value={key} onChange={e=>{setKey(e.target.value);setNotice("");setError("")}}
              placeholder={configured?"Replace API key":"Enter API key"} />
          </div>
        </div>}
        <div className="form-actions wide">
          {notice&&<span className="ok-text" role="status">{notice}</span>}
          {cloud&&configured&&<button disabled={busy} onClick={()=>void save(true)}>Remove saved key</button>}
          <button className="primary" disabled={busy||!valid} onClick={()=>void save()}>
            {busy?<Spinner compact label="Saving…" />:"Save"}
          </button>
        </div>
      </>}
    </div>
    {saved&&!cloud&&children}
  </>;
}
