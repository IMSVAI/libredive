import {channelsEnabled,chatTitle,firstUserTitle,isLiveMessage,sessionKey,sessionTitle,uniqueSessions} from "./chat-order";
import {MacUpdateNotice} from "./UpdatePanel";
import {MacPermissionsNotice} from "./MacPermissions";
import {VoiceActivity} from "./voice-activity";
import {useDictation} from "./dictation";
import "./dictation.css";
import {useState,useEffect,useRef,useLayoutEffect,useCallback} from "react";
import {createRoot} from "react-dom/client";
import {api,request,agentPath,imageLabel,when,errorText,type Catalog,type Instance,type Update} from "./api";
import {ChannelList,ChannelHeader,ChannelDialog} from "./ChannelList";
import AgentConfigMenu from "./AgentConfigMenu";
import Onboarding from "./Onboarding";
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
import AgentMessage, {permissionOptions, type ChatMessage } from "./AgentMessage";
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
  if(e.type==="permission_resolved")return lines.filter(m=>m.role!=="permission"||String(m.requestId)!==String(e.requestId));
  if(e.type==="state"&&e.instance&&!e.replay&&["idle","stopped"].includes(e.instance.state)){
    lines=lines.filter(m=>m.role!=="permission");
    if(!e.text)return lines;
  }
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
 return <Onboarding>{(ready,general)=><Workspace appearance={appearance} ready={ready} general={general}/>}</Onboarding>;
}

function Workspace({appearance,ready,general}:{general?:Instance;appearance:ReturnType<typeof useAppearance>;ready:string[]}){
 const [catalog,setCatalog]=useState<Catalog>({channels:[],sessions:[],images:[],defaultCwd:""});
 const [active,setActive]=useState<Instance>();
 const [messages,setMessages]=useState<ChatMessage[]>([]);
 const [error,setError]=useState("");
 const [live,setLive]=useState(false);
 const [settings,setSettings]=useState<""|"general"|"harness">("");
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
 const [listLoad,setListLoad]=useState<"all"|"more"|"idle">("all");
 const [pageFailed,setPageFailed]=useState(false);
 const refreshPending=useRef(false);
 const recent=useRef<Instance[]>([]);
 const [firstTurns,setFirstTurns]=useState(new Map<string,string>());
 function rememberChat(i:Instance){
   if(i.channel)return;
   recent.current=uniqueSessions([i,...recent.current]);
   setCatalog(prev=>({...prev,sessions:uniqueSessions([i,...prev.sessions])}));
 }
 const drafts=useRef(new Map<string,{prompt:string;attachments:typeof attachments}>());
 function fail(e:unknown){setError(errorText(e,"Request failed"))}
 async function list(cursor=""){
   if(loading.current){if(!cursor)refreshPending.current=true;return;}
   loading.current=true;
   setPageFailed(false);
   setListLoad(cursor?"more":"all");
   try{
     const page=await api<Catalog>("/sessions?cursor="+encodeURIComponent(cursor));
     page.channels??=[];page.sessions=uniqueSessions(page.sessions??[]);page.images??=[];
     const published=new Set(page.sessions.map(sessionKey));
     recent.current=recent.current.filter(i=>!published.has(sessionKey(i)));
     const local=recent.current;
     setCatalog(prev=>({...page,sessions:uniqueSessions(cursor
       ? [...prev.sessions,...page.sessions]
       : [...local,...page.sessions,...prev.sessions])}));
     return page;
   }catch(e){fail(e);setPageFailed(!!cursor)}finally{
     loading.current=false;
     setListLoad("idle");
     if(refreshPending.current){refreshPending.current=false;void list()}
   }
 }
 async function open(i:Instance,loaded=false){
   if(!channelsEnabled && i.channel)return;
   const ticket=++selection.current;
   try{
     if(!i.channel&&!loaded)i=await api<Instance>("/instances/load",{image:i.image,cwd:i.cwd,sessionId:i.sessionId});
     if(ticket!==selection.current || (!channelsEnabled && i.channel))return;
     if(active)drafts.current.set(active.name,{prompt,attachments});
     const draft=drafts.current.get(i.name);
     setPrompt(draft?.prompt||"");setAttachments(draft?.attachments||[]);
     setActive(i);setMessages([]);setDialog("");setError("");pinned.current=true;restart(v=>v+1);
   }catch(e){fail(e)}
 }
 useEffect(()=>{
   if(channelsEnabled && general?.name)void open(general,true);
   void list().then(page=>{
   if(!page||selection.current)return;
   const i=(channelsEnabled && page.channels[0])||page.sessions[0];
   if(i)void open(i);else setDialog("chat");
 })},[]);
 const name=active?.name;
 const [tools,setTools]=useState<ReturnType<VoiceActivity["snapshot"]>>([]);
 const voice=useDictation(prompt,setPrompt,settings||!name||active?.state==="stopped"?"":name+"-"+generation,name??"",active?.state==="running",tools,async text=>{
   await act("turns",{text,stt:true,interrupt:true});
 });
 const voiceReplies=useRef<Update[]>([]);
 useEffect(()=>{
   const batch=voiceReplies.current.splice(0);
   if(voice.status!=="listening")return;
   const bridge=(window as Window & {chrome?:{webview?:{postMessage:(s:string)=>void}}}).chrome?.webview;
   for(const e of batch){
     const reply={id:String(e.id||e.sequence),text:e.text,delta:e.type==="delta"};
     bridge?.postMessage(JSON.stringify({method:"voiceReply",value:sessionStorage.token+"|"+JSON.stringify(reply)}));
   }
 },[messages,voice.status]);
 const dictating=voice.status!=="idle";
 useEffect(()=>{
   const activity=new VoiceActivity();
   setTools([]);
   if(!name||active?.state==="stopped")return;
   let since=0;
   let running=active?.state==="running";
   let room=active!;
   let lastMessage:string|undefined;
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
             if(e.type==="tool"||e.type==="state"){
               activity.update(e);
               setTools(activity.snapshot());
             }
             if(e.type==="state"){
               if(e.instance){
                 const next=e.instance;
                 room=next;
                 setActive(next);
                 if(!e.replay && running && next.state!=="running" && !next.channel){
                   rememberChat(next);
                   void list();
                 }
                 running=next.state==="running";
               }
               if(!e.text&&(!e.instance||e.replay||e.instance.state==="running"))continue;
             }
             if(!e.replay && (e.type==="delta"||e.type==="assistant") && e.text)voiceReplies.current.push(e);
             batch.push(e);
           }
           // A replay can recover a missing title without changing the chat's position.
           const title=!room.channel && firstUserTitle(batch);
           if(title){
             const key=sessionKey(room);
             setFirstTurns(prev=>prev.has(key)?prev:new Map(prev).set(key,title));
           }
           // Promote only new messages, once per streamed response, never on history replay.
           if(!room.channel && batch.some(e=>{
             if(!isLiveMessage(e))return false;
             const id=e.type+":"+(e.id||e.sequence);
             if(lastMessage===id)return false;
             lastMessage=id;
             return true;
           })) rememberChat({...room,updatedAt:new Date().toISOString()});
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
   if(!next.channel && ["turns","turns/cancel","reset","switch"].includes(action)){
     rememberChat(action==="turns"?{...next,updatedAt:new Date().toISOString()}:next);
     void list();
   }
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
 const pendingApproval=messages.find(m=>m.role==="permission"&&m.requestId!=null);
 const [approvalRetry,retryApproval]=useState(0);
 useEffect(()=>{
   if(voice.status!=="listening"||!pendingApproval)return;
   const message=pendingApproval;
   const options=permissionOptions(message);
   const once=(kind:string)=>options.find(o=>(o.kind||o.optionId)===kind)?.optionId;
   const key=crypto.randomUUID();
   const bridge=(window as Window & {chrome?:{webview?:{postMessage:(s:string)=>void}}}).chrome?.webview;
   const show=(data:object)=>bridge?.postMessage(JSON.stringify({method:"voiceApproval",value:sessionStorage.token+"|"+JSON.stringify(data)}));
   let answered=false;
   function answer(event:Event){
     const data=(event as CustomEvent).detail;
     if(answered||data?.key!==key||typeof data.optionId!=="string")return;
     const optionId=data.optionId;
     if(optionId&&!options.some(o=>o.optionId===optionId))return;
     answered=true;
     void act("permission",{requestId:message.requestId,...(optionId?{optionId}:{cancel:true})}).then(ok=>{
       if(ok)setMessages(prev=>prev.filter(m=>m.id!==message.id));
     }).catch(e=>{fail(e);retryApproval(n=>n+1)});
   }
   window.addEventListener("voice-answer",answer);
   show({key,title:message.text||"Permission requested",options,approve:once("allow_once"),reject:once("reject_once")});
   return ()=>{window.removeEventListener("voice-answer",answer);show({})};
 },[pendingApproval,voice.status,name,generation,approvalRetry]);

 function addAttachments(items:FileList|null){
   setAttachments(prev=>[...prev,...Array.from(items||[],file=>({id:crypto.randomUUID(),file}))]);
 }
 async function send(){
   if(dictating||busy||(!prompt.trim()&&!attachments.length))return;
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
     if(dialog)setDialog("");else if(settings)setSettings("");else if(agentWorking)void cancelCurrent();
   }
   window.addEventListener("keydown",key);
   return ()=>window.removeEventListener("keydown",key);
 },[dialog,settings,agentWorking,name]);
 const current=active?.name||"";
 const images=[...catalog.images].sort((a,b)=>Number(ready.includes(b))-Number(ready.includes(a)));
 function displayRow(i:Instance){
   const key=sessionKey(i);
   const live=active && sessionKey(active)===key ? active : i;
   if(i.channel)return live;
   // Unopened history has no transcript yet. Distinguish untitled saved sessions.
   const fallback=!i.name && when(i.updatedAt) ? imageLabel(i.image)+" · "+when(i.updatedAt) : "New chat";
   const title=sessionTitle(live)||sessionTitle(i)||firstTurns.get(key)||fallback;
   return {...live,updatedAt:i.updatedAt,title,preview:chatTitle(live.preview||i.preview)};
 }
 const chats=catalog.sessions.map(displayRow);
 const header=active && (chats.find(i=>sessionKey(i)===sessionKey(active))||displayRow(active));
 return <div className="shell">
   {settings?<Settings initialTab={settings} appearance={appearance} live={live} onClose={()=>setSettings("")}/>:<>
    <div className="workspace">
      <aside className="desktop-nav">
        {channelsEnabled && <ChannelList loading={listLoad==="all"} channels={catalog.channels.map(displayRow)} current={current} onOpen={open} onAdd={()=>setDialog("channel")}/>}
        <ChannelList chat loading={listLoad==="all"} paging={listLoad==="more"} failed={pageFailed} channels={chats} current={current} onOpen={open} onAdd={()=>setDialog("chat")}
          more={catalog.next?()=>void list(catalog.next):undefined}/>
      </aside>
      <main className="conversation">
        {error&&<div className="error" role="alert" onClick={()=>setError("")}>{error}</div>}
        {voice.error && <div className="error voice-error" role="alert">
          <span>{voice.error}</span>
          <button className="dictation-dismiss" aria-label="Dismiss voice error" onClick={voice.clearError}>×</button>
        </div>}
        <MacPermissionsNotice onOpen={()=>setSettings("general")}/>
        <MacUpdateNotice/>
        <ChannelHeader channel={header} onSettings={dictating?undefined:()=>setSettings("general")}/>
        {active?<>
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
          <div className={dictating?"composer dictating":"composer"}>
        {dictating && <div role="status" className={"dictation-status "+voice.status}>
          <i className="dictation-dot"/>{voice.status==="listening"?"Listening":voice.status==="preparing"?"Preparing voice…":voice.status==="connecting"?"Connecting…":"Finishing…"}
          <meter min="0" max="1" value={voice.level}/>
          <button className="dictation-stop" disabled={voice.status==="finishing"} onClick={voice.stop}>Exit voice mode ×</button>
        </div>}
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
        {voice.available && <button type="button" className={"composer-action dictate"+(dictating?" active":"")}
          aria-label="Voice mode" aria-pressed={dictating} title="Voice mode · pauses send speech to this chat"
          disabled={busy||voice.status==="finishing"} onClick={()=>dictating?voice.stop():void voice.start()}>
          <i className="fa fa-microphone"/>
        </button>}
        <button
          className="send"
          disabled={dictating || busy || (!prompt.trim() && !attachments.length)}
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
    {dialog==="switch"&&active&&<SwitchHarnessDialog current={active.image} images={images} onCancel={()=>setDialog("")} onChanged={async image=>{await act("switch",{image})}}/>}
    {((channelsEnabled && dialog==="channel")||dialog==="chat")&&<ChannelDialog onAgents={()=>{setDialog("");setSettings("harness")}} chat={dialog==="chat"}
       onCancel={()=>setDialog("")} onDone={i=>{rememberChat(i);void open(i,true);void list()}}/>}
   </>}
 </div>
}

createRoot(document.getElementById("root")!).render(<App/>);
