import {test} from "node:test";
import assert from "node:assert/strict";
import {VoiceActivity} from "./src/voice-activity.ts";

test("Claude and Codex normalized tool updates require actual shell or file details",()=>{
  const a = new VoiceActivity();
  const emit = (id,fields)=>a.update({type:"tool",id,...fields});
  for(const kind of ["execute","edit","read","search","fetch","think","other"]) {
    for(const title of ["mcp__libredive__click","libredive.screenshot","show_message","move","scroll","drag","type_text","press_key","clipboard_read"]) {
      emit(title,{kind,title,text:title,status:"in_progress"});
      assert.deepEqual(a.snapshot(),[]);
    }
  }
  emit("claude",{kind:"execute",title:"Bash",command:"dir"});
  emit("codex",{kind:"edit",status:"pending"});
  emit("codex",{paths:["one.ts","two.ts"],status:"in_progress"});
  assert.deepEqual(a.snapshot(),[{kind:"execute",text:"dir"},{kind:"edit",text:"one.ts\ntwo.ts"}]);
  emit("claude",{kind:"other"});
  emit("codex",{status:"completed"});
  assert.deepEqual(a.snapshot(),[]);
});
