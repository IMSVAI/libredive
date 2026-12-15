import {useState,useRef,useEffect} from "react";
import {type Instance,api,when,errorText,imageLabel} from "./api";
import {Spinner} from "./ui";
import "./channels.css";

export function ChannelList({channels,current,onOpen,onAdd,chat,more}:{
 channels:Instance[];current:string;onOpen:(i:Instance)=>void;onAdd:()=>void;chat?:boolean;more?:()=>void;
}){
 const end=useRef<HTMLLIElement>(null);
 useEffect(()=>{
   if(!more||!end.current)return;
   const observer=new IntersectionObserver(([entry])=>{if(entry.isIntersecting)more()});
   observer.observe(end.current);
   return ()=>observer.disconnect();
 },[more]);
 return (<nav className="channel-list" aria-label={chat?"Chats":"Channels"}>
   <ChannelListHeader title={chat?"Chats":"Channels"} addLabel={chat?"New chat":"Add a channel"} onAdd={onAdd}/>
        <ul>
          {channels.map((channel) => {
            const isCurrent = (channel.name||channel.sessionId)===current;
            return (
              <li key={channel.name||channel.sessionId}>
                <button
                  className={["channel-item", isCurrent ? "current" : "", ""].filter(Boolean).join(" ")}
                  aria-current={isCurrent ? "page" : undefined}
                  onClick={() => onOpen(channel)}
                  title={channel.cwd || undefined}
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
          {more && <li ref={end}><Spinner compact /></li>}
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
export function ChannelDialog({chat,images,dir,onCancel,onDone}:{chat:boolean;images:string[];dir:string;onCancel:()=>void;onDone:(i:Instance)=>void}){
 const [title,setTitle]=useState("");
 const [cwd,setCwd]=useState(chat ? dir : "");
 const [image,setImage]=useState(images[0]);
 const [saving,setSaving]=useState(false);
 const [error,setError]=useState("");
 const trimmed=chat||title.trim();
 async function submit(event:React.FormEvent){
   event.preventDefault();
   if(!trimmed||saving)return;
   setSaving(true);
   try{onDone(await api<Instance>("/instances",{name:title.trim(),cwd:cwd.trim(),image,channel:!chat}))}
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
        <label>Harness<select value={image} onChange={e=>setImage(e.target.value)} required>
          {images.map(v=><option key={v} value={v}>{imageLabel(v)}</option>)}
        </select></label>
        <label>Working directory<input value={cwd} onChange={e=>setCwd(e.target.value)} placeholder={chat ? dir : "~/.libredive/channels/{channelid}"} required={chat} /></label>
        {error && <div className="error">{error}</div>}
        <footer>
          <button type="button" onClick={onCancel} disabled={saving}>
            Cancel
          </button>
          <button className="primary" disabled={saving || !trimmed}>
            {saving ? <Spinner label="Saving…" compact /> : chat ? "New chat" : "Create channel"}
          </button>
        </footer>
      </form>
    </div>
  );
}
export function ChannelHeader({channel}:{channel:Instance}){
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
    </div>
  );
}