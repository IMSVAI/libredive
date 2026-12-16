import {useEffect,useState} from "react";
import {api,AGENT_LOGINS,agentLoginLabel} from "./api";
import {Spinner} from "./ui";
import {endpoint,optionField,payload,type RoleSettings} from "./role-settings";
import {ConfigChoices, type ConfigOption} from "./AgentConfigMenu";

function HarnessChoices({advisor, options, disabled, onChange}:{
  advisor:boolean;
  options:ConfigOption[];
  disabled:boolean;
  onChange:(option:ConfigOption,value:string)=>void;
}){
  return <>
    <div className="setting-copy">
      <strong>Recommended</strong>
      <p>{advisor?"Latest Codex Astra or Claude Auto.":"Codex Luna or Claude Haiku. Turn thinking off, or choose Low if Off is unavailable."}</p>
    </div>
    {options.map(option=>
      <div key={option.id} className="setting-row setting-row-stacked" role="group" aria-label={option.name}>
        <div><strong>{option.name}</strong>
          {option.description&&<small>{option.description}</small>}
        </div>
        <ConfigChoices choices={option.options??[]} current={option.currentValue}
          disabled={disabled} onChange={value=>onChange(option,value)} />
      </div>
    )}
  </>;
}

function InterfaceFields({url,model,apiKey,configured,disabled,onChange}:{
  url:string;model:string;apiKey:string;configured:boolean;disabled:boolean;
  onChange:(field:"url"|"model"|"apiKey",value:string)=>void;
}){
  return <>
    {(["url","apiKey","model"] as const).map(field=>{
      const secret=field==="apiKey";
      const label=secret?"API key":field==="url"?"Base URL":"Model name";
      return <div key={field} className="setting-row">
        <div>
          <label htmlFor={"interface-"+field}><strong>{label}</strong></label>
          {field==="url"&&<small>HTTPS or local HTTP. The app adds /chat/completions.</small>}
          {secret&&!configured&&<small>Optional for local servers.</small>}
          {secret&&configured&&<>
            <small className="ok-text">✓ Saved</small>
            <small>Leave blank to keep the saved key.</small>
          </>}
        </div>
        <div className="agent-login-paste">
          <input id={"interface-"+field} type={secret?"password":field==="url"?"url":"text"}
            size={32} autoComplete={secret?"new-password":"off"} spellCheck={false}
            disabled={disabled} value={{url,apiKey,model}[field]}
            onChange={e=>onChange(field,e.target.value)}
            placeholder={secret?(configured?"Replace API key":"Enter API key"):label} />
        </div>
      </div>;
    })}
  </>;
}

function RoleMode({advisor,mode,disabled,onChange}:{
  advisor:boolean;mode:RoleSettings["mode"];disabled:boolean;onChange:(mode:RoleSettings["mode"])=>void;
}){
  const role=advisor?"Advisor":"Interface";
  return <div className="setting-row">
    <div><strong>{advisor?"Advisor":"Mode"}</strong>
      <small>{mode==="off"?"The main agent handles tasks without "+role+".":
        advisor?"Ask a shared advisor for help with difficult decisions.":
        mode==="api"?"Each request sends a screenshot to the API endpoint below.":
        "Each request includes a screenshot for the selected harness."}</small>
    </div>
    <span>
      <select aria-label={role+" mode"} value={mode} disabled={disabled}
        onChange={e=>{
          const value=e.target.value;
          if(value==="off"||value==="harness"||(!advisor&&value==="api"))onChange(value);
        }}>
        <option value="off">Off</option>
        <option value="harness">AI Harness</option>
        {!advisor&&<option value="api">LLM API</option>}
      </select>
    </span>
  </div>;
}

export default function RolePanel({advisor=false}:{advisor?:boolean}){
  const path=advisor?"/settings/advisor":"/settings/interface";
  const [saved,setSaved]=useState<RoleSettings>();
  const [draft,setDraft]=useState<RoleSettings>();
  const [key,setKey]=useState("");
  const [error,setError]=useState("");
  const [notice,setNotice]=useState("");
  const [busy,setBusy]=useState(false);
  const [refresh,reload]=useState(0);
  const [loading,setLoading]=useState(false);
  const [optionsError,setOptionsError]=useState(false);
  const [retryOptions,retry]=useState(0);

  function load(s:RoleSettings){
    setSaved(s);setDraft(s);setKey("");setOptionsError(false);
  }
  useEffect(()=>{
    let live=true;
    setError("");
    api<RoleSettings>(path).then(s=>{if(live)load(s)}).catch(()=>{
      if(live)setError("Could not load settings.");
    });
    return ()=>{live=false};
  },[path,refresh]);

  const image=draft?.image;
  const useAPI=draft?.mode==="api";
  const harness=draft?.mode==="harness";
  useEffect(()=>{
    setOptionsError(false);
    setLoading(false);
    if(!image||!harness||(image===saved?.image&&saved.configOptions?.length))return;
    let live=true;
    setLoading(true);
    api<RoleSettings>(path+"?image="+encodeURIComponent(image)).then(s=>{
      if(live)setDraft(d=>d&&{...d,configOptions:s.configOptions});
    }).catch(()=>{if(live)setOptionsError(true)}).finally(()=>{if(live)setLoading(false)});
    return ()=>{live=false};
  },[path,image,harness,saved,retryOptions]);

  function change(patch:Partial<RoleSettings>){
    setDraft(d=>d&&{...d,...patch});setError("");setNotice("");
  }
  const address=endpoint(draft?.baseUrl??"");
  const reuse=!!saved?.configured&&draft?.baseUrl.trim()===saved.baseUrl;
  const valid=draft&&(harness?!!image:!useAPI||address&&draft.apiModel.trim()&&(address.local||reuse||key.trim()));
  async function save(clear=false){
    if(!saved||!draft||busy||(!clear&&!valid))return;
    setBusy(true);setNotice("");setError("");
    try{
      const next=await api<RoleSettings>(path,payload(clear?saved:draft,key,clear));
      load(next);setNotice(clear?"API key removed.":"Settings saved.");
    }catch(e){
      setError(e instanceof Error&&"status" in e&&e.status===409
        ?"A request is running. Try again when it finishes.":"Could not save settings. Check your choices and try again.");
    }finally{setBusy(false)}
  }

  const options:ConfigOption[]=[{id:"image",name:"Harness",type:"select",currentValue:image??"",
    options:AGENT_LOGINS.map(value=>({value,name:agentLoginLabel[value]}))}];
  if(draft&&image&&!loading){
    for(const option of draft.configOptions??[]){
      const field=optionField(option);
      if(!field||options.some(o=>o.id===field))continue;
      const choices=option.type==="boolean"?[{value:"false",name:"Off"},{value:"true",name:"On"}]:option.options??[];
      if(!choices.length)continue;
      options.push({...option,id:field,currentValue:draft[field],options:[
        {value:"",name:"Harness default"},...choices.filter(c=>c.value!=="")
      ]});
    }
  }
  return <>
    <h2>{advisor?"Advisor":"Interface"}</h2>
    <div className="settings-card">
      {error&&<div className="error" role="alert">{error}</div>}
      {!draft||!saved?(error?<button onClick={()=>reload(n=>n+1)}>Retry</button>:<Spinner label="Loading settings…" />):<>
        {<RoleMode advisor={advisor} mode={draft.mode} disabled={busy} onChange={mode=>{
          setKey("");change({...saved,mode});
        }}/>}
        {draft.mode==="off"?null:useAPI?<InterfaceFields url={draft.baseUrl} model={draft.apiModel} apiKey={key}
          configured={reuse} disabled={busy} onChange={(field,value)=>{
            if(field==="apiKey"){setKey(value);change({})}
            else if(field==="url"){setKey("");change({baseUrl:value})}
            else change({apiModel:value});
          }}/>:
          <HarnessChoices advisor={advisor} options={options} disabled={busy} onChange={(option,value)=>{
            if(option.id==="image"){
              if(value!==image)change(value===saved.image?
                {image:value,model:saved.model,effort:saved.effort,configOptions:saved.configOptions}:
                {image:value,model:"",effort:"",configOptions:[]});
            }else if(option.id==="model"&&value!==draft.model)change({model:value,effort:""});
            else if(option.id==="effort")change({effort:value});
          }}/>}
        {useAPI&&draft.baseUrl&&!address&&<div role="alert" className="error">Use HTTPS or a local loopback HTTP address without credentials, a query or a fragment.</div>}
        {harness&&loading&&<Spinner label="Loading model options…" />}
        {harness&&optionsError&&<div className="setting-row" role="alert">Could not load harness options.
          <button onClick={()=>retry(n=>n+1)}>Retry</button></div>}
        <div className="form-actions wide">
          {notice&&<span className="ok-text" role="status">{notice}</span>}
          {useAPI&&saved.configured&&<button disabled={busy} onClick={()=>void save(true)}>Remove saved key</button>}
          <button className="primary" disabled={busy||!valid||(draft.mode==="off"&&saved.mode==="off")||(harness&&(loading||optionsError))} onClick={()=>void save()}>
            {busy?<Spinner compact label="Saving…" />:"Save"}
          </button>
        </div>
      </>}
    </div>
  </>;
}
