import {useState,useRef,useEffect} from "react";
import {type Instance,api,when,errorText,AGENT_LOGINS,agentLoginLabel} from "./api";
import {Spinner} from "./ui";
import "./channels.css";
import {ConfigChoices} from "./AgentConfigMenu";

export function ChannelList({channels,current,onOpen,onAdd,chat,more,loading,paging,failed}:{
 loading:boolean;paging?:boolean;failed?:boolean;
 channels:Instance[];current:string;onOpen:(i:Instance)=>void;onAdd:()=>void;chat?:boolean;more?:()=>void;
}){
 const end=useRef<HTMLLIElement>(null);
 useEffect(()=>{
   if(!more||loading||paging||failed||!end.current)return;
   const observer=new IntersectionObserver(([entry])=>{if(entry.isIntersecting)more()});
   observer.observe(end.current);
   return ()=>observer.disconnect();
 },[more,loading,paging,failed]);
 return (<nav className="channel-list" aria-busy={loading||!!paging} aria-label={chat?"Chats":"Channels"}>
   <ChannelListHeader title={chat?"Chats":"Channels"} addLabel={chat?"New chat":"Add a channel"} onAdd={onAdd}/>
        {loading && <div className="list-loading"><Spinner compact label={chat?"Loading chats…":"Loading channels…"} /></div>}
        <ul>
          {channels.map((channel) => {
            const isCurrent = (channel.name||channel.sessionId)===current;
            return (
              <li key={channel.sessionId ? JSON.stringify([channel.image,channel.sessionId]) : channel.name}>
                <button
                  className={["channel-item", isCurrent ? "current" : "", ""].filter(Boolean).join(" ")}
                  aria-current={isCurrent ? "page" : undefined}
                  onClick={() => onOpen(channel)}
                >
                  <span className="channel-row">
                    <span className="channel-hash" aria-hidden="true">{chat?"":"#"}</span>
                    <span className="channel-title">{channel.title||channel.name||"New chat"}</span>
                    {channel.state==="running" && <span className="channel-busy" aria-label="a bot is working" title="A bot is working" />}
                    {!chat && channel.updatedAt && <span className="channel-when">{when(channel.updatedAt)}</span>}
                  </span>
                  {channel.preview && (
                    <span className="channel-last">
                      {channel.preview}
                    </span>
                  )}
                </button>
              </li>
            );
          })}
          {more && <li ref={end} style={{minHeight:1}}>
            {paging && <div className="list-loading"><Spinner compact label="Loading more chats…" /></div>}
            {failed && <button onClick={more}>Retry loading chats</button>}
          </li>}
        </ul>
    </nav>
  );
}

/** Make a channel, or rename one (with channel given). */
export function ChannelListHeader({ title, addLabel, onAdd }: { title: string; addLabel: string; onAdd: () => void }) {
  return <div className="channel-list-head">
    <h2>{title}</h2>
    <button type="button" className="icon" onClick={onAdd} aria-label={addLabel} title={addLabel}>
      <i className="fa fa-plus" aria-hidden="true" />
    </button>
  </div>;
}
export function ChannelDialog({chat,onCancel,onDone,onAgents}:{onAgents:()=>void;chat:boolean;onCancel:()=>void;onDone:(i:Instance)=>void}){
 const [title,setTitle]=useState("");
 const [image,setImage]=useState("");
 const [ready,setReady]=useState<string[]>();
 useEffect(()=>{
   let live=true;
   api<{ready:string[]}>("/onboarding").then(status=>{
     if(!live)return;
     setReady(status.ready);
     setImage(status.ready.find(id=>AGENT_LOGINS.some(agent=>agent===id))||"");
   }).catch(e=>{if(live)setError(errorText(e,"Could not check agents"))});
   return ()=>{live=false};
 },[]);
 const [saving,setSaving]=useState(false);
 const [error,setError]=useState("");
 const trimmed=chat||title.trim();
 async function submit(event:React.FormEvent){
   event.preventDefault();
   if(!trimmed||saving||!ready?.includes(image))return;
   setSaving(true);
   try{onDone(await api<Instance>("/instances",{name:title.trim(),cwd:"",image,channel:!chat}))}
   catch(e){setError(errorText(e,"Could not create session"));setSaving(false)}
 }
  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !saving) onCancel();
      }}
    >
      <form className="new-agent-dialog channel-dialog" onSubmit={submit}>
        <header>
          <div>
            <h2>{chat?"New chat":"New channel"}</h2>
          </div>
          <button type="button" className="icon" onClick={onCancel} disabled={saving} aria-label="Close">
            <i className="fa fa-times" />
          </button>
        </header>
        {!chat && (         <label>
          Name
          <div className="channel-name-input">
            <span aria-hidden="true">#</span>
            <input
              autoFocus
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              placeholder="taxes"
              maxLength={60}
              spellCheck={false}
            />
          </div>
        </label>)}
        <section className="config-option" role="group" aria-label="Harness">
          <h3>Harness</h3>
          <ConfigChoices current={image} onChange={setImage} disabled={saving}
            choices={AGENT_LOGINS.map(value=>({value,name:agentLoginLabel[value],
              disabled:!ready?.includes(value),
              description:ready?.includes(value)?undefined:"Set up this agent in Settings → AI Harness"}))} />
          {!ready && !error && <Spinner compact label="Checking agents…" />}
          {ready && AGENT_LOGINS.some(id=>!ready.includes(id)) &&
            <div className="setting-copy"><button type="button" disabled={saving} onClick={onAgents}
              style={{borderRadius:6,fontSize:11,minHeight:26,padding:"2px 6px"}}>Go to AI Harness Settings</button></div>}
        </section>
        {error && <div className="error">{error}</div>}
        <footer>
          <button type="button" onClick={onCancel} disabled={saving}>
            Cancel
          </button>
          <button className="primary" disabled={saving || !trimmed || !ready?.includes(image)}>
            {saving ? <Spinner label="Saving…" compact /> : chat ? "New chat" : "Create channel"}
          </button>
        </footer>
      </form>
    </div>
  );
}
export function ChannelHeader({channel,onSettings}:{channel?:Instance;onSettings?:()=>void}){
  return (
    <div className="channel-header">
      {channel && (
        <div className="channel-header-name">
          <h1>
            {channel.channel && <span aria-hidden="true">#</span>}
            {channel.title||channel.name||"New chat"}
          </h1>
        </div>
      )}
      <button className="icon account" disabled={!onSettings} onClick={onSettings} title="Settings" aria-label="Settings"><i className="fa fa-cog"/></button>
    </div>
  );
}