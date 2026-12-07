import { useEffect, useRef, useState } from "react";
import { api, message, response } from "./api";
import { useI18n } from "./i18n";

// useVoice is the chat's voice: the microphone (what is said is written
// out by the server and given to heard), reading a reply aloud, and the
// voice mode, where a reply is read and the microphone listens again until
// one stops speaking. audio says what the server can do.
export function useVoice(
  onError: (why: string) => void,
  heard: (text: string, conversing: boolean) => void,
) {
  const { t } = useI18n();
  const [audio, setAudio] = useState({ transcribe: false, speech: false });
  // loaded: the server said what voice there is (or could not): before,
  // none is not known yet
  const [loaded, setLoaded] = useState(false);
  const [recording, setRecording] = useState(false);
  const [on, setOn] = useState(false);
  // reading is the text being read aloud, by its key: waiting for the
  // voice, then playing; null when nothing is read
  const [reading, setReading] = useState<{
    key: string;
    playing: boolean;
  } | null>(null);
  const recorder = useRef<MediaRecorder | null>(null);
  const media = useRef<MediaStream | null>(null);
  const playback = useRef<HTMLAudioElement | null>(null);
  const speakAbort = useRef<AbortController | null>(null);
  const speakSeq = useRef(0);
  const starting = useRef(false);
  // conversing is on as a ref too: the recorder's handlers run later.
  const conversing = useRef(false);
  const heardRef = useRef(heard);
  heardRef.current = heard;
  function stopPlayback() {
    speakSeq.current++;
    speakAbort.current?.abort();
    speakAbort.current = null;
    playback.current?.pause();
    playback.current = null;
    setReading(null);
  }
  useEffect(() => {
    api<typeof audio>("/v1/audio")
      .then(setAudio)
      .catch((e) => onError(message(e)))
      .finally(() => setLoaded(true));
    return () => {
      media.current?.getTracks().forEach((x) => x.stop());
      conversing.current = false;
      stopPlayback();
    };
  }, []);
  function stopConversing(e: unknown) {
    onError(message(e));
    conversing.current = false;
    setOn(false);
  }
  // speak reads value aloud; true once it was read to the end, false
  // when it was stopped or failed.
  async function speak(value: string, key = ""): Promise<boolean> {
    stopPlayback();
    const seq = speakSeq.current;
    const abort = new AbortController();
    speakAbort.current = abort;
    setReading({ key, playing: false });
    try {
      for (const part of speechParts(value, 4096)) {
        if (speakSeq.current !== seq) return false;
        const r = await response("/v1/audio/speech", {
          method: "POST",
          signal: abort.signal,
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ text: part }),
        });
        const url = URL.createObjectURL(await r.blob());
        try {
          if (speakSeq.current !== seq) return false;
          await new Promise<void>((resolve, reject) => {
            const a = new Audio(url);
            playback.current = a;
            const onAbort = () => {
              a.pause();
              resolve();
            };
            abort.signal.addEventListener("abort", onAbort, { once: true });
            a.onended = () => {
              abort.signal.removeEventListener("abort", onAbort);
              resolve();
            };
            a.onerror = () => {
              abort.signal.removeEventListener("abort", onAbort);
              reject(new Error(t("error")));
            };
            a.play()
              .then(() => {
                if (speakSeq.current === seq)
                  setReading({ key, playing: true });
              })
              .catch(reject);
          });
        } finally {
          URL.revokeObjectURL(url);
        }
      }
      return speakSeq.current === seq;
    } catch (e) {
      if (!abort.signal.aborted) stopConversing(e);
      return false;
    } finally {
      if (speakSeq.current === seq) setReading(null);
    }
  }
  async function listen() {
    if (starting.current || recording) return;
    starting.current = true;
    try {
      if (!navigator.mediaDevices || !window.MediaRecorder)
        throw new Error(t("notSupported"));
      stopPlayback();
      const ms = await navigator.mediaDevices.getUserMedia({ audio: true });
      media.current?.getTracks().forEach((x) => x.stop());
      media.current = ms;
      const rec = new MediaRecorder(ms);
      recorder.current = rec;
      const chunks: BlobPart[] = [];
      rec.ondataavailable = (e) => chunks.push(e.data);
      rec.onstop = async () => {
        ms.getTracks().forEach((x) => x.stop());
        setRecording(false);
        try {
          const blob = new Blob(chunks, { type: rec.mimeType });
          const r = await response("/v1/audio/transcriptions", {
            method: "POST",
            headers: { "Content-Type": blob.type },
            body: blob,
          });
          const { text } = (await r.json()) as { text: string };
          heardRef.current(text, conversing.current);
        } catch (e) {
          onError(message(e));
        }
      };
      rec.start();
      setRecording(true);
      if (conversing.current) stopOnSilence(rec, ms);
    } catch (e) {
      stopConversing(e);
    } finally {
      starting.current = false;
    }
  }
  return {
    audio,
    loaded,
    recording,
    on,
    reading,
    // read reads value aloud under key, or stops it if it is being read.
    // key names it for its button: the answer's own text, which stays
    // the same when the conversation is loaded again.
    read: (value: string, key: string) =>
      reading?.key === key ? stopPlayback() : void speak(value, key),
    // toggleRecording starts or stops the microphone.
    toggleRecording: () =>
      recording ? recorder.current?.stop() : void listen(),
    // toggle turns the voice mode on (listening at once) or off.
    toggle: () => {
      const next = !on;
      conversing.current = next;
      setOn(next);
      if (next) void listen();
      else {
        stopPlayback();
        if (recording) recorder.current?.stop();
      }
    },
    // afterReply reads a reply aloud and listens again, in voice mode.
    afterReply: async (text?: string) => {
      // a reply stopped by another read is not followed by listening:
      // it would cut that read off
      if (conversing.current && text && !(await speak(text))) return;
      if (conversing.current) void listen();
    },
  };
}

// speechParts splits value into non-empty chunks of at most limit Unicode
// code points, preferring whitespace boundaries and never splitting a
// surrogate pair.
export function speechParts(value: string, limit: number): string[] {
  const chars = Array.from(value.trim());
  const out: string[] = [];
  for (let at = 0; at < chars.length;) {
    let end = Math.min(at + limit, chars.length);
    if (end < chars.length) {
      let cut = end;
      while (cut > at + limit / 2 && !/\s/.test(chars[cut - 1])) cut--;
      if (cut > at + limit / 2) end = cut;
    }
    const part = chars.slice(at, end).join("").trim();
    if (part) out.push(part);
    at = end;
  }
  return out;
}

// stopOnSilence stops rec once one has spoken and then been silent for a
// moment (1.4s), so that the voice mode needs no button.
function stopOnSilence(rec: MediaRecorder, ms: MediaStream) {
  const context = new AudioContext();
  if (context.state === "suspended") void context.resume();
  const analyser = context.createAnalyser();
  context.createMediaStreamSource(ms).connect(analyser);
  const samples = new Uint8Array(analyser.fftSize);
  let speaking = false;
  let lastSound = performance.now();
  const timer = setInterval(() => {
    if (rec.state !== "recording") {
      clearInterval(timer);
      void context.close();
      return;
    }
    analyser.getByteTimeDomainData(samples);
    const volume = Math.sqrt(
      samples.reduce((s, x) => s + ((x - 128) / 128) ** 2, 0) / samples.length,
    );
    if (volume > 0.015) {
      speaking = true;
      lastSound = performance.now();
    }
    if (speaking && performance.now() - lastSound > 1400) rec.stop();
  }, 100);
}
