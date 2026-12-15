import {useEffect,useState} from "react";
import {api} from "./api";
import {ConfigChoices} from "./AgentConfigMenu";
import {Spinner} from "./ui";

const providers=[
  {value:"local",name:"Local Whisper"},
  {value:"openai",name:"OpenAI Whisper API"},
  {value:"google",name:"Google Cloud Speech-to-Text"},
  {value:"azure",name:"Azure Speech"},
];
const path="/settings/whisper/provider";
type Status={provider:string;configured:Record<string,boolean>;region:string;languageCode:string};
const label=(id:string)=>providers.find(p=>p.value===id)?.name;

export default function SpeechProvider({children}:{children:React.ReactNode}){
  const [saved,setSaved]=useState<Status>();
  const [provider,select]=useState("local");
  const [region,setRegion]=useState("");
  const [language,setLanguage]=useState("");
  const [key,setKey]=useState("");
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState("");
  const [refresh,reload]=useState(0);
  const [notice,setNotice]=useState("");

  function load(s:Status){
    setSaved(s);
    select(s.provider);
    setRegion(s.region||"");
    setLanguage(s.languageCode||"");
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

  const cloud=provider!=="local";
  const configured=!!saved?.configured?.[provider];
  const azure=provider==="azure";
  const required=azure||provider==="google";
  const valid=(!required||!!language.trim())&&(!cloud||((configured||!!key.trim())&&(!azure||!!region.trim())));
  async function save(clearKey=false){
    if(busy||(!clearKey&&!valid))return;
    setBusy(true);setError("");setNotice("");
    try{
      const next=await api<Status>(path,clearKey?{provider,clearKey:true}:{
        provider,apiKey:cloud&&key.trim()?key.trim():undefined,
        region:azure?region.trim():undefined,languageCode:cloud?language.trim():undefined,
      });
      load(next);
      setNotice(clearKey?"API key removed.":"Speech recognition settings saved.");
    }catch{
      // Never echo a provider response that might contain credentials.
      setError(clearKey?"Could not remove the API key.":"Could not save settings. Check your key and provider details.");
    }finally{setBusy(false)}
  }
  return <>
    <h2>Speech recognition</h2>
    <div className="settings-card">
      {error&&<div role="alert" className="error">{error}</div>}
      {!saved?(error?<button onClick={()=>reload(n=>n+1)}>Retry</button>:<Spinner label="Loading providers…" />):<>
        <section className="config-option" role="group" aria-label="Speech provider">
          <h3>Provider</h3>
          <ConfigChoices choices={providers} current={provider} disabled={busy}
            onChange={id=>{if(id!==provider){select(id);setKey("");setError("");setNotice("");setRegion(saved.region||"");setLanguage(saved.languageCode||((id==="google"||id==="azure")?navigator.language:""))}}}/>
        </section>
        <div className="setting-copy">Active provider · {label(saved.provider)}</div>
        {cloud&&<>
          <div className="setting-copy">Voice audio is sent to {label(provider)} for transcription. Provider charges may apply.</div>
          <label className="setting-row">API key
            <input key={provider} type="password" autoComplete="new-password" spellCheck={false}
              disabled={busy} value={key} onChange={e=>setKey(e.target.value)}
              placeholder={configured?"Saved · leave blank to keep":"Enter API key"} />
          </label>
          {azure&&<label className="setting-row">Azure region
            <input disabled={busy} value={region} placeholder="koreacentral" onChange={e=>setRegion(e.target.value)} />
          </label>}
          <label className="setting-row">Language code {required?"(required)":"(optional)"}
            <input disabled={busy} value={language} required={required} placeholder="ko-KR" onChange={e=>setLanguage(e.target.value)} />
          </label>
        </>}
        <div className="form-actions wide">
          {cloud&&configured&&<button disabled={busy} onClick={()=>void save(true)}>Remove saved key</button>}
          <button className="primary" disabled={busy||!valid} onClick={()=>void save()}>
            {busy?<Spinner compact label="Saving…" />:"Save"}
          </button>
        </div>
        {notice&&<div className="setting-copy" role="status">{notice}</div>}

      </>}
    </div>
    {saved&&!cloud&&children}
  </>;
}
