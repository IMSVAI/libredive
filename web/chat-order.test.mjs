import {test} from "node:test";
import assert from "node:assert/strict";
import {uniqueSessions,isLiveMessage} from "./src/chat-order.ts";

const row=(sessionId,updatedAt,image="claude")=>({sessionId,image,updatedAt,title:sessionId});
const ids=rows=>rows.map(i=>i.image+"/"+i.sessionId);

test("first page, live merge, older refetch and overlapping next page stay newest first",()=>{
  const old=row("a","2026-12-01T00:00:00Z");
  const recent=row("b","2026-12-02T00:00:00Z");
  const page=uniqueSessions([old,recent,row("bad","")]);
  assert.deepEqual(ids(page),["claude/b","claude/a","claude/bad"]);
  const live={...old,name:"room-a",state:"running",title:"New chat",updatedAt:"2026-12-03T00:00:00Z"};
  const merged=uniqueSessions([...page,live,...page,row("a","2026-12-02T09:00:00.000012Z","codex")]);
  assert.deepEqual(ids(merged),["claude/a","codex/a","claude/b","claude/bad"]);
  assert.equal(merged[0].name,"room-a");
  assert.equal(merged[0].title,"a");
  assert.equal(merged[0].updatedAt,live.updatedAt);
  assert.deepEqual(ids(uniqueSessions([...merged,row("b","2026-12-05T00:00:00Z")])),["claude/b","claude/a","codex/a","claude/bad"]);
});
test("offsets, nanosecond timestamps and undated items",()=>{
 const list=uniqueSessions([row("a","2026-12-01T09:00:00.000000001+09:00"),row("bad","?"),row("b","2026-12-01T00:00:00.000000002Z"),row("empty","")]);
 assert.deepEqual(ids(list),["claude/b","claude/a","claude/bad","claude/empty"]);
});
test("only new messages advance activity",()=>{
 for(const type of ["delta","assistant","user"]){
  assert.ok(isLiveMessage({type}));
  assert.equal(isLiveMessage({type,replay:true}),false);
 }
 for(const type of ["state","tool","permission"])assert.equal(isLiveMessage({type}),false);
});
