import type {Instance,Update} from "./api";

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
  for(const item of items){
    const key=sessionKey(item);
    const prior=rows.get(key);
    if(!prior){rows.set(key,item);continue}
    const latest=newestFirst(item,prior)<0?item:prior;
    // History can supply a title while an unpublished turn has the newest date.
    const live=prior.name?prior:item.name?item:latest;
    const title=[prior,item].find(i=>i.title && i.title!==i.image && i.title!=="New chat")?.title;
    rows.set(key,{...live,updatedAt:latest.updatedAt,title:title||live.title,
      preview:latest.preview||live.preview});
  }
  return [...rows.values()].sort(newestFirst);
}
