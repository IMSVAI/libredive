import {useState,useEffect,useRef,useLayoutEffect,useCallback} from "react";
import {createRoot} from "react-dom/client";
import {api,request,agentPath,imageLabel,errorText,type Catalog,type Instance,type Update} from "./api";
import {ChannelList,ChannelHeader,ChannelDialog} from "./ChannelList";
import AgentConfigMenu from "./AgentConfigMenu";
import Settings from "./Settings";
import SwitchHarnessDialog from "./SwitchHarnessDialog";
import {initializeTheme,useAppearance} from "./appearance";
import {Spinner} from "./ui";
import "font-awesome/css/font-awesome.min.css";
import "./styles.css";
import "./mobile.css";
import "./account.css";
import "./loading.css";
import "./dialog.css";
import "./agent-controls.css";
import "./themes.css";
import "./workspace.css";
import "./imrs-base.css";
import AgentMessage, { type ChatMessage } from "./AgentMessage";
function BroomIcon() {
  return (
    <svg className="broom-icon" viewBox="0 0 24 24" width="13" height="13" aria-hidden="true">
      <path
        fill="currentColor"
        d="M20.7 2.3a1 1 0 0 0-1.4 0l-7.1 7.1-1.2-1.2a1 1 0 0 0-1.4 0l-1.3 1.3 5.3 5.3 1.3-1.3a1 1 0 0 0 0-1.4l-1.2-1.2 7.1-7.1a1 1 0 0 0 0-1.4zM8 10.6l-4.6 4.6a1 1 0 0 0-.2 1.1l.9 2-1.8 1.8 1.4 1.4 1.8-1.8 2 .9a1 1 0 0 0 1.1-.2l4.6-4.6z"
      />
    </svg>
  );
}
function AttachmentThumbnail({ file }: { file: File }) {
  const [preview, setPreview] = useState("");
  useEffect(() => {
    if (!["image/png", "image/jpeg", "image/gif", "image/webp"].includes(file.type)) return;
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  return preview
    ? <img src={preview} alt="" onError={() => setPreview("")} />
    : <i className="fa fa-file-o" aria-hidden="true" />;
}
import "./desktop.css";
initializeTheme();

function merge(lines:ChatMessage[],e:Update){
  const role=e.type==="user"?"user":e.type==="tool"?"tool":e.type==="permission"?"permission":e.type==="state"?"system":"agent";
  const id=role+":"+(e.id||e.sequence);
  const index=lines.findIndex(line=>line.id===id);
  const old=lines[index];
  const message:ChatMessage={...old,id,role,text:e.type==="delta"?(old?.text||"")+(e.text||""):e.title||e.text||old?.text||"",
    toolKind:e.kind||old?.toolKind,toolStatus:e.status||old?.toolStatus,details:e.details||old?.details,
    images:e.image?.startsWith("data:image/")?[e.image]:old?.images,requestId:e.requestId,options:e.options};
  if(index<0)return [...lines,message];
  const copy=lines.slice();copy[index]=message;return copy;
}

function App(){
 const appearance=useAppearance(true);
 const [catalog,setCatalog]=useState<Catalog>({channels:[],sessions:[],images:[],defaultCwd:""});
 const [active,setActive]=useState<Instance>();
 const [messages,setMessages]=useState<ChatMessage[]>([]);
 const [error,setError]=useState("");
 const [live,setLive]=useState(false);
 const [settings,setSettings]=useState(false);
 const [dialog,setDialog]=useState("");
 const [generation,restart]=useState(0);
 const [prompt,setPrompt]=useState("");
 const [attachments,setAttachments]=useState<{id:string;file:File}[]>([]);
 const [busy,setBusy]=useState(false);
 const attachmentInput=useRef<HTMLInputElement>(null);
 const messagesRef=useRef<HTMLDivElement>(null);
 const pinned=useRef(true);
 const selection=useRef(0);
 const loading=useRef(false);
 const drafts=useRef(new Map<string,{prompt:string;attachments:typeof attachments}>());
 function fail(e:unknown){setError(errorText(e,"Request failed"))}
 async function list(cursor=""){
   if(loading.current)return;
   loading.current=true;
   try{
     const page=await api<Catalog>("/sessions?cursor="+encodeURIComponent(cursor));
     page.channels??=[];page.sessions??=[];page.images??=[];
     setCatalog(prev=>({...page,sessions:cursor?[...prev.sessions,...page.sessions.filter(x=>!prev.sessions.some(y=>x.sessionId===y.sessionId))]:page.sessions}));
     return page;
   }catch(e){fail(e)}finally{loading.current=false}
 }
 async function open(i:Instance,loaded=false){
   const ticket=++selection.current;
   try{
     if(!i.channel&&!loaded)i=await api<Instance>("/instances/load",{image:i.image,cwd:i.cwd,sessionId:i.sessionId});
     if(ticket!==selection.current)return;
     if(active)drafts.current.set(active.name,{prompt,attachments});
     const draft=drafts.current.get(i.name);
     setPrompt(draft?.prompt||"");setAttachments(draft?.attachments||[]);
     setActive(i);setMessages([]);setDialog("");setError("");pinned.current=true;restart(v=>v+1);
   }catch(e){fail(e)}
 }
 useEffect(()=>{void list().then(page=>{
   if(!page||selection.current)return;
   const i=page.channels[0]||page.sessions[0];
   if(i)void open(i);else setDialog("chat");
 })},[]);
 const name=active?.name;
 useEffect(()=>{
   if(!name||active?.state==="stopped")return;
   let since=0;
   const controller=new AbortController();
   const {signal}=controller;
   async function follow(){
     while(!signal.aborted){
       try{
         const res=await request(agentPath(name!)+"/events?since="+since,undefined,signal);
         const reader=res.body!.pipeThrough(new TextDecoderStream()).getReader();
         let buf="";
         setLive(true);
         while(!signal.aborted){
           const {done,value}=await reader.read();
           if(done||signal.aborted)break;
           const lines=(buf+value).split("\n");buf=lines.pop()!;
           const batch:Update[]=[];
           for(const line of lines){
             if(!line.trim())continue;
             const e:Update=JSON.parse(line);
             if(e.type==="error")throw Error(e.text);
             if(e.sequence<=since)continue;
             since=e.sequence;
             if(e.type==="state"){
               if(e.instance)setActive(e.instance);
               if(!e.text)continue;
             }
             batch.push(e);
           }
           if(batch.length)setMessages(prev=>batch.reduce(merge,prev));
         }
       }catch(e){if(!signal.aborted)fail(e)}
       if(signal.aborted)return;
       setLive(false);
       await new Promise(resolve=>setTimeout(resolve,1500));
     }
   }
   void follow();
   return ()=>{controller.abort();setLive(false)};
 },[name,generation,active?.state==="stopped"]);
 useLayoutEffect(()=>{
   const el=messagesRef.current;
   if(el&&pinned.current)el.scrollTop=el.scrollHeight;
 },[messages,settings,active?.state]);
 async function act(action:string,body:unknown={}){
   const ticket=selection.current;
   const next=await api<Instance>(agentPath(name!)+"/"+action,body);
   if(ticket!==selection.current)return false;
   if(["reset","switch","start"].includes(action))await open(next,true);
   else setActive(next);
   return true;
 }
 const permission=useCallback((message:ChatMessage,optionId:string)=>{
   void act("permission",{requestId:message.requestId,optionId}).then(ok=>{
     if(ok)setMessages(prev=>prev.filter(m=>m.id!==message.id));
   }).catch(fail)
 },[name,generation]);
 function addAttachments(items:FileList|null){
   setAttachments(prev=>[...prev,...Array.from(items||[],file=>({id:crypto.randomUUID(),file}))]);
 }
 async function send(){
   if(busy||(!prompt.trim()&&!attachments.length))return;
   const ticket=selection.current;
   setBusy(true);setError("");
   try{
     if(attachments.reduce((n,a)=>n+a.file.size,0)>11*1024*1024)throw Error("Attachments exceed 11 MiB");
     const files=await Promise.all(attachments.map(({file})=>new Promise((resolve,reject)=>{
       const reader=new FileReader();
       reader.onload=()=>resolve({name:file.name,mimeType:file.type||"application/octet-stream",data:String(reader.result).split(",")[1]});
       reader.onerror=()=>reject(reader.error);reader.readAsDataURL(file);
     })));
     if(ticket!==selection.current)return;
     if(active?.state==="stopped"){
       const next=await api<Instance>(agentPath(name!)+"/start",{});
       if(ticket!==selection.current)return;
       setActive(next);setMessages([]);restart(v=>v+1);
     }
     if(ticket===selection.current&&await act("turns",{text:prompt,attachments:files,interrupt:true})){
       setPrompt(v=>v===prompt?"":v);setAttachments(prev=>prev.filter(a=>!attachments.includes(a)));pinned.current=true;
     }
   }catch(e){fail(e)}finally{setBusy(false)}
 }
 const agentWorking=active?.state==="running";
 const cancelCurrent=()=>act("turns/cancel").catch(fail);
 useEffect(()=>{
   function key(e:KeyboardEvent){
     if(e.key!=="Escape"||document.querySelector("dialog[open],details[open]"))return;
     if(dialog)setDialog("");else if(settings)setSettings(false);else if(agentWorking)void cancelCurrent();
   }
   window.addEventListener("keydown",key);
   return ()=>window.removeEventListener("keydown",key);
 },[dialog,settings,agentWorking,name]);
 const current=active?.name||"";
 const rows=(items:Instance[])=>items.map(i=>active&&(i.name===active.name||i.sessionId&&i.sessionId===active.sessionId)?active:i);
 return <div className="shell">
   {settings?<Settings appearance={appearance} live={live} images={catalog.images} onClose={()=>setSettings(false)}/>:<>
    <header><div className="brand">{logo}libredive</div>
      <button className="icon account" onClick={()=>setSettings(true)} title="Settings" aria-label="Settings"><i className="fa fa-cog"/></button>
    </header>
    <div className="workspace">
      <aside className="desktop-nav">
        <ChannelList channels={rows(catalog.channels)} current={current} onOpen={open} onAdd={()=>setDialog("channel")}/>
        <ChannelList chat channels={rows(catalog.sessions)} current={current} onOpen={open} onAdd={()=>setDialog("chat")}
          more={catalog.next?()=>void list(catalog.next):undefined}/>
      </aside>
      <main className="conversation">
        {error&&<div className="error" role="alert" onClick={()=>setError("")}>{error}</div>}
        {active?<>
          <ChannelHeader channel={active}/>
              <div className="conversation-head">
                <div>
                  <b>
                    {active.bot||imageLabel(active.image)}
                      <i className="fa fa-star head-core" title="Operator bot" aria-label="Operator bot" />
                  </b>
                  <span>
                    {imageLabel(active.image)}
                    {" · "}{active.state}
                  </span>
                </div>
                <div className="pane-toggles">
            <AgentConfigMenu snapshot={{name:active.name,turn:agentWorking?"running":"idle",queue:[],pendingRequests:[],lastSequence:0,
              autoApprove:active.autoApprove,configOptions:active.configOptions||[]}}
              onChange={async(o,value)=>{await act("config",{configId:o.id,value}).catch(fail)}}
              onAutoApproveChange={async enabled=>{await act("auto-approve",{enabled}).catch(fail)}}
              onReset={()=>{if(confirm("Start a new session?"))void act("reset").catch(fail)}} resetIcon={<BroomIcon/>}
              running={active.state!=="stopped"} onToggleRunning={()=>void act(active.state==="stopped"?"start":"stop").catch(fail)}
              onSwitchHarness={()=>setDialog("switch")}/>
          </div></div>
          <div className="conversation-column">
          <div className="messages-area">
            <div className="messages" ref={messagesRef} onScroll={e=>{const el=e.currentTarget;pinned.current=el.scrollHeight-el.scrollTop-el.clientHeight<80}}>
              {messages.map((message,j)=><AgentMessage key={message.id} message={message}
                separated={j>0&&messages[j-1].role==="tool"&&message.role==="agent"} onPermission={permission}/>)}
          {agentWorking && (
            <div className="running-turn">
              <Spinner label="Running…" />
            </div>
          )}
        </div>
          </div>
          <div className="composer">
        {!!attachments.length && (
          <div className="composer-attachments">
            {attachments.map(({ id, file }) => (
              <div className="attachment-preview" key={id}>
                <AttachmentThumbnail file={file} />
                <span>{file.name || "clipboard-file"}</span>
                <button
                  type="button"
                  onClick={() =>
                    setAttachments((current) => current.filter((item) => item.id !== id))
                  }
                  aria-label={`Remove ${file.name || "clipboard-file"}`}
                >
                  <i className="fa fa-times" />
                </button>
              </div>
            ))}
          </div>
        )}
        <button
          className="composer-action attach-image"
          type="button"
          onClick={() => attachmentInput.current?.click()}
          disabled={busy}
          title="Attach files"
          aria-label="Attach files"
        >
          <i className="fa fa-paperclip" />
        </button>
        <input
          ref={attachmentInput}
          hidden
          type="file"
          multiple
          onChange={(event) => {
            void addAttachments(event.target.files);
            event.currentTarget.value = "";
          }}
        />
        <textarea
          value={prompt}
          onChange={(event) => setPrompt(event.target.value)}
          onPaste={(event) => {
            const files = event.clipboardData.files;
            if (files.length) {
              event.preventDefault();
              void addAttachments(files);
            }
          }}
          onKeyDown={(event) => {
            // An Enter pressed while an input method is composing belongs to
            // the input method: it commits the syllable being assembled.
            if (event.nativeEvent.isComposing || event.keyCode === 229) return;
            if (event.key === "Enter" && !event.shiftKey) {
              event.preventDefault();
              void send();
            }
          }}
          placeholder={"Message "+(active.bot||imageLabel(active.image))+"…"} rows={2}
        />
        {agentWorking && (
          <button
            className="composer-action stop-turn"
            type="button"
            onClick={() => void cancelCurrent()}
            title="Stop current turn (Esc)"
          >
            <i className="fa fa-stop" />
          </button>
        )}
        <button
          className="send"
          disabled={busy || (!prompt.trim() && !attachments.length)}
          onClick={() => void send()}
          title={agentWorking ? "Send now: stops the current turn and starts on this" : "Send"}
        >
          {busy ? (
            <i className="fa fa-circle-o-notch fa-spin" aria-hidden="true" />
          ) : (
            <i
              className="fa fa-paper-plane"
              aria-hidden="true"
            />
          )}
        </button>
      </div>
          </div>
        </>:<div className="empty"><button onClick={()=>setDialog("chat")}>New chat</button></div>}
      </main>
    </div>
    {dialog==="switch"&&active&&<SwitchHarnessDialog current={active.image} images={catalog.images} onCancel={()=>setDialog("")} onChanged={async image=>{await act("switch",{image})}}/>}
    {(dialog==="channel"||dialog==="chat")&&<ChannelDialog chat={dialog==="chat"} images={catalog.images} dir={catalog.defaultCwd}
       onCancel={()=>setDialog("")} onDone={i=>{void open(i,true);void list()}}/>}
   </>}
 </div>
}
  const logo = (
    <svg viewBox="120 184 566 464" width="30" height="25" aria-hidden="true" focusable="false" style={{ flex: "none" }}>
      <path fill="currentColor" d="M 367,196 C 336,222 329,258 378,260 L 421,260 C 466,261 479,224 440,196 C 472,190 510,217 519,247 C 531,291 604,291 649,333 C 675,357 679,385 654,398 C 615,419 552,411 500,442 C 444,475 454,548 277,641 C 345,597 395,547 370,491 C 348,440 264,422 181,405 C 148,396 127,378 142,350 C 165,306 210,306 260,280 C 294,262 285,237 310,216 C 326,202 349,191 367,196 Z" />
    </svg>
  );
createRoot(document.getElementById("root")!).render(<App/>);

