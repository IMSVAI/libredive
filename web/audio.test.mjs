// Run with node --test audio.test.mjs (Node 22.18+).
import {test} from "node:test";
import assert from "node:assert/strict";
import {startMic} from "./src/audio.ts";

test("80ms PCM packets preserve samples and flush the tail exactly once", async () => {
  const port = {};
  const source = {connect: () => source, gain: {}};
  let closed = 0;
  const mocks = {
    navigator: {mediaDevices: {getUserMedia: async () => ({getTracks: () => []})}},
    AudioContext: class {
      audioWorklet = {addModule: async () => {}};
      createMediaStreamSource() {return source}
      createGain() {return source}
      close() {closed++}
    },
    AudioWorkletNode: class {port=port; connect(){return source}},
  };
  const originals = Object.getOwnPropertyDescriptors(globalThis);
  try {
    for (const [key,value] of Object.entries(mocks))
      Object.defineProperty(globalThis,key,{value,configurable:true});
    const frames = [];
    const mic = await startMic(buffer => frames.push(new Int16Array(buffer)));
    for(let i=0;i<21;i++) port.onmessage({data:new Float32Array(128).fill(i<10?-1:1)});
    assert.deepEqual(frames.map(f=>f.length),[1280,1280]);
    mic.stop();
    mic.stop();
    assert.equal(closed,1);
    assert.deepEqual(frames.map(f=>f.length),[1280,1280,128]);
    assert.ok(frames[0].every(v=>v===-32768));
    assert.ok(frames[1].every(v=>v===32767));
    assert.ok(frames[2].every(v=>v===32767));
  } finally {
    for (const key of Object.keys(mocks)) {
      if (originals[key]) Object.defineProperty(globalThis,key,originals[key]);
      else delete globalThis[key];
    }
  }
});