import { api } from "./api";
import { startMic, type Mic } from "./audio";
import { useCallback, useEffect, useRef, useState } from "react";

// imrs dictation adapted for local Whisper and Parrot capture.
export type DictationStatus = "idle" | "connecting" | "preparing" | "listening" | "finishing";

// How long Stop waits for the transcript of what was said just before it.
// The microphone itself is closed at once.
const FINISH_WAIT_MS = 30000;

function joinText(...parts: string[]) {
  let out = "";
  for (const part of parts) {
    if (!part) continue;
    out = out && !/\s$/.test(out) && !/^\s/.test(part) ? `${out} ${part}` : out + part;
  }
  return out;
}

type Capture = {
  socket: WebSocket;
  mic: Mic;
  // Closes the microphone and waits briefly for the last transcript.
  readyTimer?: number;
  finish?: () => void;
};

export function useDictation(prompt: string, setPrompt: (value: string) => void, scope: string, chatID:string, running:boolean, tools:{kind?:string;text:string}[], onPause: (text:string)=>Promise<void>) {
  const [available, setAvailable] = useState(false);
  const [status, setStatus] = useState<DictationStatus>("idle");
  const [level, setLevel] = useState(0);
  const [error, setError] = useState("");
  const [heard, setHeard] = useState(false);

  const epoch = useRef(0);
  const preparing = useRef(false);
  const mock = useRef(false);
  const capture = useRef<Capture | null>(null);
  // The prompt is base + committed + partial. base is what was in the box
  // before (or what the person typed since); committed is every final
  // transcript; partial is the utterance in progress.
  const base = useRef("");
  const committed = useRef("");
  const [transcript,setTranscript] = useState("");
  const partial = useRef("");
  const rawPartial = useRef("");
  // After the person edits the box mid-utterance, the part of that utterance
  // already in the box is theirs now and must not be added again.
  const skip = useRef("");
  // parrot decodes silence too, and whisper hears "감사합니다." or "아멘" in
  // it. Only what arrives between the VAD's speech.start and the final that
  // closes that utterance is speech.
  const speaking = useRef(false);
  const written = useRef<string | null>(null);
  const promptRef = useRef(prompt);
  promptRef.current = prompt;

  useEffect(() => {
    let live = true;
    setAvailable(false);
    if (scope) void api<{available:boolean;preparing?:boolean;mock?:boolean}>("/dictation").then(value=>{
      if(live){preparing.current=!!value.preparing;mock.current=!!value.mock;setAvailable(value.available)}
    }).catch(()=>{});
    return () => {
      live = false;
    };
  }, [scope]);

  const write = useCallback(() => {
    const value = joinText(base.current, committed.current, partial.current);
    written.current = value;
    setPrompt(value);
  }, [setPrompt]);

  // Anything that changes the prompt other than us — typing, sending, a
  // restored draft — becomes the new base.
  useEffect(() => {
    if (written.current === null || prompt === written.current) return;
    base.current = prompt;
    committed.current = "";
    partial.current = ""; setTranscript("");
    skip.current = rawPartial.current;
    written.current = prompt;
  }, [prompt]);

  const release = useCallback(() => {
    epoch.current++;
    const current = capture.current;
    capture.current = null;
    if (current) {
      clearTimeout(current.readyTimer);
      current.mic.stop();
      if (current.socket.readyState <= WebSocket.OPEN) {
        try {
          if (current.socket.readyState === WebSocket.OPEN)
            current.socket.send(JSON.stringify({ type: "stop" }));
        } catch {
          /* closing anyway */
        }
        current.socket.close();
      }
    }
    written.current = null;
    rawPartial.current = "";
    skip.current = "";
    setLevel(0);
    setStatus("idle");
  }, []);

  const strip = (text: string) => {
    const trimmed = text.trim();
    if (skip.current && trimmed.startsWith(skip.current))
      return trimmed.slice(skip.current.length).trim();
    return trimmed;
  };

  const start = useCallback(async () => {
    if (capture.current) return;
    setError("");
    setHeard(false);
    setStatus("connecting");
    base.current = promptRef.current;
    committed.current = "";
    partial.current = ""; setTranscript("");
    rawPartial.current = "";
    skip.current = "";
    speaking.current = false;
    written.current = promptRef.current;

    const ticket = ++epoch.current;
    let ready = false;
    let mic: Mic;
    let socket: WebSocket | undefined;
    try {
      let last = 0;
      mic = mock.current ? {stop(){}} : await startMic(pcm=>{
        if(!ready || ticket!==epoch.current || socket?.readyState!==WebSocket.OPEN) return;
        if (socket.bufferedAmount > 32000 * 10) {
          setError("The speech service is falling behind. Try another speech provider in Settings → Speech.");
          release();
          return;
        }
        socket.send(pcm);
      }, level=>{
        if(performance.now()-last>65){last=performance.now();setLevel(Math.min(1,level*4))}
      });
    } catch (reason) {
      if(ticket!==epoch.current)return;
      setError(reason instanceof DOMException && reason.name==="NotAllowedError" ?
        "Microphone access was denied." : "The microphone could not be started.");
      release();
      return;
    }
    if(ticket!==epoch.current){mic.stop();return}
    try {
      socket = mock.current ? mockSocket() : new WebSocket("ws://"+location.host+"/api/dictation/ws",["dictation","bearer."+sessionStorage.token]);
    } catch {mic.stop();setError("Could not connect to the speech service.");release();return}
    const current: Capture = { socket, mic };
    capture.current = current;
    const sent = new Set<number>();
    let queue = Promise.resolve();
    if (preparing.current) setStatus("preparing");
    current.readyTimer = window.setTimeout(()=>{
      if(capture.current===current){setError("The speech service did not respond.");release()}
    },100_000);
    let finishTimer = 0;

    socket.onmessage = (event) => {
      if (typeof event.data !== "string" || capture.current !== current) return;
      let frame: { type?: string; text?: string; message?: string; reason?: string; utteranceId?:number };
      try {
        frame = JSON.parse(event.data);
      } catch {
        return;
      }
      switch (frame.type) {
        case "preparing":
          if (!ready) setStatus("preparing");
          break;
        case "ready":
          ready = true;
          preparing.current = false;
          clearTimeout(current.readyTimer);
          setStatus((value) => (value === "connecting" || value === "preparing" ? "listening" : value));
          break;
        case "speech.start":
          speaking.current = true;
          setHeard(true);
          break;
        case "partial":
          if (!speaking.current) break;
          rawPartial.current = (frame.text || "").trim();
          partial.current = strip(frame.text || "");
          setTranscript(partial.current);
          write();
          break;
        case "final": {
          if (typeof frame.utteranceId==="number" && sent.has(frame.utteranceId)) break;
          const wasSpeech = speaking.current;
          speaking.current = false;
          const text = wasSpeech ? strip(frame.text || "") : "";
          if (frame.reason==="pause" && !finishTimer && text && typeof frame.utteranceId==="number") {
            if (!sent.has(frame.utteranceId)) {
              sent.add(frame.utteranceId);
              queue = queue.then(()=>onPause(text)).catch(e=>{
                setError("Could not send voice message. "+String(e));
                if (capture.current===current) {setPrompt(joinText(base.current,text,partial.current));release()}
              });
            }
          } else committed.current = joinText(committed.current, text);
          partial.current = ""; setTranscript("");
          rawPartial.current = "";
          skip.current = "";
          write();
          if (finishTimer) {
            clearTimeout(finishTimer);
            release();
          }
          break;
        }
        case "error":
          setError(frame.message || "The speech service reported an error.");
          release();
          break;
      }
    };
    socket.onclose = (event) => {
      if (capture.current !== current) return;
      clearTimeout(current.readyTimer);
      clearTimeout(finishTimer);
      // release() detaches a deliberate close before calling socket.close().
      setError(previous => previous || "Voice connection closed unexpectedly ("+event.code+"). "+
        (event.reason || "Try again or select another speech provider in Settings → Speech."));
      // Whatever was showing as a partial stays: it is the best we have.
      committed.current = joinText(committed.current, partial.current);
      partial.current = ""; setTranscript("");
      release();
    };
    socket.onerror = () => {
      if (capture.current === current) setError("The speech service is not reachable.");
    };
    current.finish = () => {
      if (finishTimer) return;
      if (!ready) return release();
      mic.stop();
      if (capture.current !== current) return;
      if (current.socket.readyState !== WebSocket.OPEN) {
        committed.current = joinText(committed.current, partial.current);
        partial.current = ""; setTranscript("");
        release();
        return;
      }
      setStatus("finishing");
      setLevel(0);
      current.socket.send(JSON.stringify({ type: "flush" }));
      finishTimer = window.setTimeout(() => {
        if (capture.current !== current) return;
        committed.current = joinText(committed.current, partial.current);
        partial.current = ""; setTranscript("");
        write();
        setError("The speech service timed out while finishing. Check the draft before sending.");
        release();
      }, FINISH_WAIT_MS);
    };

  }, [release, write, onPause]);

  const stop = useCallback(() => {
    const current = capture.current;
    if (!current) return release();
    if (current.finish) current.finish();
    else release();
  }, [release]);

  // Leaving the page must not leave a microphone open.
  useEffect(() => {
    window.addEventListener("voice-stop",stop);
    window.addEventListener("pagehide",release);
    return ()=>{ window.removeEventListener("voice-stop",stop);window.removeEventListener("pagehide",release);release() };
  }, [release,stop,scope]);
  useEffect(()=>{
    const bridge=(window as Window & {chrome?:{webview?:{postMessage:(s:string)=>void}}}).chrome?.webview;
    bridge?.postMessage(JSON.stringify({method:"voice",value:sessionStorage.token+"|"+JSON.stringify({status,chatID,running,partial:transcript,tools:status==="listening"&&running?tools:[]})}));
  },[status,chatID,running,tools,transcript]);

  return { available, status, level, error, heard, start, stop, clearError: () => setError("") };
}

// Demo mode never requests a microphone or contacts the real speech service.
function mockSocket(): WebSocket {
  const send = (frame:object)=>socket.onmessage?.(new MessageEvent("message",{data:JSON.stringify(frame)}));
  const socket = {
    readyState: WebSocket.OPEN,
    close(){},
    send(data:string){if(JSON.parse(data).type==="flush")queueMicrotask(()=>send({type:"final",reason:"flush",text:"Demo draft"}))},
  } as unknown as WebSocket;
  queueMicrotask(()=>send({type:"preparing"}));
  setTimeout(()=>send({type:"ready"}),500);
  setTimeout(()=>{send({type:"speech.start"});send({type:"partial",text:"Demo"})},700);
  setTimeout(()=>{
    const final = {type:"final",reason:"pause",text:"Demo voice message",utteranceId:1};
    send(final);send(final);send({type:"speech.start"});send({type:"partial",text:"Demo draft"});
  },1200);
  return socket;
}