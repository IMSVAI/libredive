// Capture from Parrot b494f11 web/src/live/audio.ts, without playback.

const SEND_RATE = 16000;

export interface Mic {
  stop(): void;
}

/** Requires a secure context (https or localhost); throws otherwise. */
export async function startMic(onFrame: (pcm: ArrayBuffer) => void, onLevel?: (level: number) => void): Promise<Mic> {
  if (!navigator.mediaDevices?.getUserMedia) {
    throw new Error("이 주소에서는 브라우저가 마이크를 허용하지 않습니다. https 주소로 열어 주세요");
  }
  const stream = await navigator.mediaDevices.getUserMedia({
    audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
  });
  let context: AudioContext;
  try { context = new AudioContext({sampleRate:SEND_RATE}); }
  catch(e){ stream.getTracks().forEach(t=>t.stop()); throw e; }
  try {
    await context.audioWorklet.addModule("/dictation-worklet.js");
    const source = context.createMediaStreamSource(stream);
    const node = new AudioWorkletNode(context, "capture");
    // A worklet quantum is only 8 ms. Batch 80 ms so that slow inference
    // does not fill a message-count-limited queue with tiny frames.
    const packet = new Int16Array(SEND_RATE * 80 / 1000);
    let used = 0;
    let stopped = false;
    node.port.onmessage = (event: MessageEvent<Float32Array>) => {
      const floats = event.data;
      let peak = 0;
      for (let i = 0; i < floats.length; i++) {
        const v = Math.max(-1, Math.min(1, floats[i]));
        peak = Math.max(peak, Math.abs(v));
        packet[used++] = v < 0 ? v * 0x8000 : v * 0x7fff;
        if (used === packet.length) {
          used = 0;
          onFrame(packet.slice().buffer);
        }
      }
      onLevel?.(peak);
    };
    source.connect(node);
    // Keep the graph running without echoing the mic to the speakers.
    const sink = context.createGain();
    sink.gain.value = 0;
    node.connect(sink).connect(context.destination);
    if (context.state==="suspended") await context.resume();
    return {
      stop() {
        if (stopped) return;
        stopped = true;
        node.port.onmessage = null;
        stream.getTracks().forEach((t) => t.stop());
        void context.close();
        if (used) onFrame(packet.slice(0,used).buffer);
      },
    };
  } catch (e) {
    stream.getTracks().forEach(t=>t.stop());
    void context.close();
    throw e;
  }
}