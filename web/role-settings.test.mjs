import {test} from "node:test";
import assert from "node:assert/strict";
import {endpoint,optionField,payload} from "./src/role-settings.ts";

test("recognizes ACP aliases without exposing unrelated controls",()=>{
  for(const id of ["reasoning_effort","effort","thought-level","thinkingLevel","thinking","reasoning"])
    assert.equal(optionField({id}),"effort");
  assert.equal(optionField({id:"custom",category:"model-id"}),"model");
  assert.equal(optionField({id:"mode"}),undefined);
});

test("API addresses allow HTTPS and loopback HTTP only",()=>{
  for(const url of ["http://localhost:8000/v1","http://127.0.0.1","http://[::1]"])assert.equal(endpoint(url).local,true);
  assert.equal(endpoint("https://api.example.org/v1").local,false);
  for(const url of ["http://example.org","http://localhost.example.org","https://a:b@example.org","https://example.org/?key=x","file:///a","invalid"])assert.equal(endpoint(url),undefined);
});

test("send full editable settings without leaking keys or server-only metadata",()=>{
  const draft={mode:"api",image:"codex",model:"luna",effort:"none",baseUrl:"https://example.org",apiModel:"demo"};
  const state={...draft,configured:true,configOptions:[]};
  assert.deepEqual(payload(state," "),draft);
  assert.deepEqual(payload(state," synthetic "),{...draft,apiKey:"synthetic"});
  assert.deepEqual(payload(state,"synthetic",true),{...draft,clearKey:true});
  assert.deepEqual(payload({...state,mode:"harness"},"synthetic"),{...draft,mode:"harness"});
});

test("off retains saved role fields without sending keys or clearing credentials",()=>{
  const off={mode:"off",image:"codex",model:"luna",effort:"none",baseUrl:"https://example.org",apiModel:"demo"};
  assert.deepEqual(payload({...off,configured:true,configOptions:[]},"unsaved"),off);
  assert.deepEqual(payload(off,"",true),{...off,clearKey:true});
});
