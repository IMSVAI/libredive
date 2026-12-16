import type {Instance,Update} from "./api";

export const channelsEnabled = false;

// Provider history sometimes starts with a truncated copy of the harness context.
export function chatTitle(value?:string){
  const text=(value||"").trim().replace(/^\[STT\]\s*/,"").split("[Voice mode:")[0].trim();
  if(/^(?:#\s*AGENTS\.md instructions\b|You have just been started\. No messages|\[Libredive helper result |<!-- libredive:begin -->|<(?:instructions|environment_context|system-reminder|system|developer_instructions|permissions instructions)\b)/i.test(text))return "";
  return text;
}

export function sessionTitle(i:Instance){
  const title=chatTitle(i.title);
  return title===i.image || title==="New chat" ? "" : title;
}

export function firstUserTitle(batch:Update[]){
  for(const event of batch){
    if(event.type!=="user")continue;
    const text=chatTitle(event.text);
    if(text)return Array.from(text.replace(/\s+/g," ")).slice(0,100).join("");
  }
  return "";
}

// A provider can take a turn to publish a new session. Keep local rows until
// they appear in history, and use provider-scoped IDs across all pages.
export function sessionKey(i:Instance){
  return i.sessionId ? JSON.stringify([i.image,i.sessionId]) : i.name;
}

export function isLiveMessage(e:Update){
  return !e.replay && (e.type==="user" || e.type==="delta" || e.type==="assistant");
}

// Compare RFC3339Nano instants across offsets, including sub-millisecond ties.
function activity(value:string){
  const ms=Date.parse(value);
  return Number.isFinite(ms)?ms:-Infinity;
}
function fraction(value:string){
  return Number((value?.match(/\.(\d+)/)?.[1]||"").padEnd(9,"0").slice(3,9));
}
function newestFirst(a:Instance,b:Instance){
  const diff=activity(b.updatedAt)-activity(a.updatedAt);
  if(Number.isNaN(diff))return 0;
  return diff || fraction(b.updatedAt)-fraction(a.updatedAt);
}

export function uniqueSessions(items:Instance[]){
  const rows=new Map<string,Instance>();
  for(const row of items){
    if(row.channel)continue;
    const item={...row,title:sessionTitle(row)};
    const key=sessionKey(item);
    const prior=rows.get(key);
    if(!prior){rows.set(key,item);continue}
    const latest=newestFirst(item,prior)<0?item:prior;
    // History can supply a title while an unpublished turn has the newest date.
    const live=prior.name?prior:item.name?item:latest;
    rows.set(key,{...live,updatedAt:latest.updatedAt,title:prior.title||item.title,
      preview:latest.preview||live.preview});
  }
  return [...rows.values()].sort(newestFirst);
}
