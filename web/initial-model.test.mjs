import {test} from "node:test";
import assert from "node:assert/strict";
import {initialModel} from "./src/initial-model.ts";

test("speech setup prefers active installed, then installed, then smallest by size",()=>{
  const models=[{id:"small",sizeBytes:460,installed:true},{id:"tiny",sizeBytes:75,installed:false},{id:"base",sizeBytes:140,installed:true}];
  assert.equal(initialModel(models,"base"),"base");
  assert.equal(initialModel(models,"tiny"),"small");
  assert.equal(initialModel(models,""),"small");
  assert.equal(initialModel(models.map(m=>({...m,installed:false})),"base"),"tiny");
  assert.equal(initialModel([],""),"");
});
