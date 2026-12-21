import { useEffect, useRef, useState } from "react";
import { api, message, response } from "./api";
import { useI18n } from "./i18n";

// recorderTypes: what is asked of MediaRecorder, in order
const recorderTypes = [
  "audio/webm;codecs=opus",
  "audio/ogg;codecs=opus",
  "audio/mp4",
];
const maxInitialSilenceMs = 15_000;
const maxRecordMs = 120_000;
// voiceBits: the recording's rate, enough for speech
const voiceBits = 32_000;
// speechLevel: the loudness (RMS) above which one is speaking
const speechLevel = 0.015;
// a dictation's piece ends at a pause this long after words, once it is
// minPieceMs long; the voice mode's turn at a silence of replySilenceMs
const pieceSilenceMs = 700;
const minPieceMs = 1500;
const replySilenceMs = 1400;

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
  // transcribing: what was said is being turned into text (21/12,
  // Antonio: a pause with nothing said of it)
  const [transcribing, setTranscribing] = useState(false);
  const [on, setOn] = useState(false);
  // reading is the text being read aloud, by its key: waiting for the
  // voice, then playing; null when nothing is read
  const [reading, setReading] = useState<{
    key: string;
    playing: boolean;
  } | null>(null);
  const mounted = useRef(true);
  // session: the microphone open now (its end and cancel), null when closed
  const session = useRef<{
    seq: number;
    end: () => void;
    cancel: () => void;
  } | null>(null);
  const media = useRef<MediaStream | null>(null);
  // wave: what the microphone hears, for the wave drawn while it listens
  const [wave, setWave] = useState<AnalyserNode | null>(null);
  const playback = useRef<HTMLAudioElement | null>(null);
  const speakAbort = useRef<AbortController | null>(null);
  // transcribing_: the pieces being written out, to abort
  const transcribing_ = useRef(new Set<AbortController>());
  const speakSeq = useRef(0);
  const listenSeq = useRef(0);
  const starting = useRef(false);
  // stopAfterStart: let go while the microphone was still opening
  const stopAfterStart = useRef(false);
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
    if (mounted.current) setReading(null);
  }
  function cancelRecording() {
    listenSeq.current++;
    stopAfterStart.current = false;
    transcribing_.current.forEach((x) => x.abort());
    transcribing_.current.clear();
    const s = session.current;
    session.current = null;
    s?.cancel();
    media.current?.getTracks().forEach((x) => x.stop());
    media.current = null;
    if (mounted.current) {
      setRecording(false);
      setTranscribing(false);
      setWave(null);
    }
  }
  useEffect(() => {
    mounted.current = true;
    api<typeof audio>("/v1/audio")
      .then((info) => {
        if (mounted.current) setAudio(info);
      })
      .catch((e) => {
        if (mounted.current) onError(message(e));
      })
      .finally(() => {
        if (mounted.current) setLoaded(true);
      });
    return () => {
      mounted.current = false;
      conversing.current = false;
      cancelRecording();
      stopPlayback();
    };
  }, []);
  function stopConversing(e?: unknown) {
    if (e !== undefined && mounted.current) onError(message(e));
    conversing.current = false;
    if (mounted.current) setOn(false);
  }
  // speak reads value aloud; true once it was read to the end, false
  // when it was stopped or failed.
  async function speak(value: string, key = ""): Promise<boolean> {
    stopPlayback();
    const seq = speakSeq.current;
    const abort = new AbortController();
    speakAbort.current = abort;
    if (mounted.current) setReading({ key, playing: false });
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
                if (speakSeq.current === seq && mounted.current)
                  setReading({ key, playing: true });
              })
              .catch((err) => {
                abort.signal.removeEventListener("abort", onAbort);
                reject(err);
              });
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
      if (speakSeq.current === seq && mounted.current) setReading(null);
    }
  }
  async function listen() {
    if (starting.current || session.current) return;
    starting.current = true;
    stopAfterStart.current = false;
    const seq = ++listenSeq.current;
    const forVoiceMode = conversing.current;
    try {
      if (!navigator.mediaDevices || !window.MediaRecorder)
        throw new Error(t("notSupported"));
      stopPlayback();
      // the models' connections opened while the microphone opens: the
      // first piece said does not wait for them (21/12: 2.8 s cold, 1.2 s
      // warm); the voice mode's reply is read, its voice warmed too
      void response("/v1/audio/warm" + (forVoiceMode ? "?speech" : ""), {
        method: "POST",
      }).catch(() => {});
      const ms = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (
        !mounted.current ||
        listenSeq.current !== seq ||
        stopAfterStart.current ||
        (forVoiceMode && !conversing.current)
      ) {
        ms.getTracks().forEach((x) => x.stop());
        stopAfterStart.current = false;
        return;
      }
      record(ms, seq);
    } catch (e) {
      cancelRecording();
      if (mounted.current) stopConversing(e);
    } finally {
      starting.current = false;
    }
  }
  // record listens on ms. A dictation goes in pieces: each pause after
  // words ends one, written out while one goes on talking, the pieces
  // given to heard in order (21/12, Antonio: the text came only at the
  // end, after a pause; the model writes out whole files only). The voice
  // mode is one piece, ended by a longer silence.
  function record(ms: MediaStream, seq: number) {
    const live = () => mounted.current && listenSeq.current === seq;
    media.current?.getTracks().forEach((x) => x.stop());
    media.current = ms;
    let context: AudioContext | null = null;
    let timer: ReturnType<typeof setInterval> | null = null;
    let cleaned = false;
    type Piece = { rec: MediaRecorder; spoke: boolean; at: number };
    let cur: Piece | null = null;
    const cleanup = () => {
      if (cleaned) return;
      cleaned = true;
      if (timer !== null) {
        clearInterval(timer);
        timer = null;
      }
      ms.getTracks().forEach((x) => x.stop());
      if (media.current === ms) media.current = null;
      if (context) {
        const ctx = context;
        context = null;
        try {
          void ctx.close();
        } catch {
          /* already closed */
        }
      }
      // never the state of a microphone opened since
      const mine = !session.current || session.current.seq === seq;
      if (session.current?.seq === seq) session.current = null;
      if (mounted.current && mine) {
        setRecording(false);
        setWave(null);
      }
    };
    let type: string | undefined;
    let analyser!: AnalyserNode;
    let samples!: Uint8Array<ArrayBuffer>;
    let startedAt = 0;
    let lastSound = 0;
    let spokeEver = false;
    let pieces = 0;
    let bytes = 0;
    let pending = 0;
    let ended = false;
    let stopped = false;
    let failed = false;
    let heardAny = false;
    let delivered = Promise.resolve();
    // done: the last piece stopped and every one written out
    const done = () => {
      if (!stopped || pending > 0 || !live()) return;
      setTranscribing(false);
      if (bytes === 0) {
        onError(t("recordingEmpty"));
        if (conversing.current) stopConversing();
      } else if (conversing.current && !heardAny && !failed) stopConversing();
    };
    const writeOut = (blob: Blob) => {
      pending++;
      setTranscribing(true);
      const abort = new AbortController();
      transcribing_.current.add(abort);
      const text = response("/v1/audio/transcriptions", {
        method: "POST",
        signal: abort.signal,
        headers: { "Content-Type": blob.type },
        body: blob,
      })
        .then((r) => r.json() as Promise<{ text: string }>)
        .then((x) => x.text.trim());
      delivered = delivered.then(async () => {
        try {
          const said = await text;
          if (!live() || !said) return;
          heardAny = true;
          heardRef.current(said, conversing.current);
        } catch (e) {
          if (abort.signal.aborted || !live() || failed) return;
          failed = true;
          onError(message(e));
          if (conversing.current) stopConversing();
        } finally {
          transcribing_.current.delete(abort);
          pending--;
          done();
        }
      });
    };
    const startPiece = () => {
      // a voice needs no more than 32 kbit/s of Opus: a lighter piece
      // goes up sooner (the browser's own is 128)
      const rec = new MediaRecorder(ms, {
        ...(type ? { mimeType: type } : {}),
        audioBitsPerSecond: voiceBits,
      });
      const piece: Piece = { rec, spoke: false, at: performance.now() };
      const chunks: BlobPart[] = [];
      const first = ++pieces === 1;
      rec.ondataavailable = (e) => chunks.push(e.data);
      rec.onerror = () => {
        if (!live() || failed) return;
        failed = true;
        cleanup();
        onError(t("error"));
        if (conversing.current) stopConversing();
      };
      rec.onstop = () => {
        const last = ended && cur === piece;
        if (last) cleanup();
        if (!live()) return;
        const mime =
          rec.mimeType ||
          (chunks[0] instanceof Blob ? chunks[0].type : "") ||
          "audio/webm";
        const blob = new Blob(chunks, { type: mime });
        bytes += blob.size;
        // a piece of silence after the words is not sent; a dictation all
        // quiet is (the level may miss a soft voice)
        if (blob.size > 0 && (piece.spoke || (first && last))) writeOut(blob);
        if (last) {
          stopped = true;
          done();
        }
      };
      rec.start();
      cur = piece;
    };
    const end = () => {
      if (ended) return;
      ended = true;
      if (cur && cur.rec.state === "recording") return cur.rec.stop();
      // the recorder stopped by itself (the microphone gone): no last
      // piece will come, the dictation ends here (audit 21/12: stuck on
      // stop, no click answered)
      cleanup();
      if (!live()) return;
      stopped = true;
      done();
    };
    const cancel = () => {
      if (cur && cur.rec.state === "recording") {
        try {
          cur.rec.stop();
        } catch {
          /* recorder already stopping/stopped */
        }
      }
      cleanup();
    };
    const cut = () => {
      const old = cur;
      if (old && old.rec.state === "recording") {
        try {
          old.rec.stop();
        } catch {
          /* recorder already stopping/stopped */
        }
      }
      try {
        startPiece();
      } catch (e) {
        cleanup();
        if (live() && !failed) {
          failed = true;
          onError(message(e));
          if (conversing.current) stopConversing();
        }
      }
    };
    try {
      context = new AudioContext();
      if (context.state === "suspended") void context.resume();
      analyser = context.createAnalyser();
      analyser.fftSize = 1024;
      context.createMediaStreamSource(ms).connect(analyser);
      samples = new Uint8Array(analyser.fftSize);
      // WebKitGTK's own choice, mp4, records nothing from a real
      // microphone (no GStreamer profile, audit 21/12): Opus asked first
      type = recorderTypes.find((x) => MediaRecorder.isTypeSupported?.(x));
      startedAt = performance.now();
      lastSound = startedAt;
      session.current = { seq, end, cancel };
      // the microphone lost (unplugged, the sound server restarted, taken
      // away): what was said so far is written out, nothing waits
      ms.getTracks().forEach((x) =>
        x.addEventListener("ended", end, { once: true }),
      );
      startPiece();
      timer = setInterval(() => {
        if (!live()) {
          return cancel();
        }
        if (ended) return;
        analyser.getByteTimeDomainData(samples);
        const volume = Math.sqrt(
          samples.reduce((a, x) => a + ((x - 128) / 128) ** 2, 0) /
            samples.length,
        );
        const now = performance.now();
        if (volume > speechLevel) {
          if (cur) cur.spoke = true;
          spokeEver = true;
          lastSound = now;
        }
        if (!spokeEver && now - startedAt > maxInitialSilenceMs) {
          // nothing said: the voice mode ends, a dictation stops, quietly
          if (conversing.current) {
            cancelRecording();
            stopConversing();
          } else {
            cancelRecording();
          }
          return;
        }
        if (now - startedAt > maxRecordMs) return end();
        if (conversing.current) {
          if (spokeEver && now - lastSound > replySilenceMs) end();
        } else if (
          cur?.spoke &&
          now - lastSound > pieceSilenceMs &&
          now - cur.at > minPieceMs
        )
          cut();
      }, 100);
      setRecording(true);
      setWave(analyser);
    } catch (e) {
      cleanup();
      throw e;
    }
  }
  return {
    audio,
    loaded,
    recording,
    // while the microphone listens, the pieces before are being written
    // out unseen: the wheel is for after
    transcribing: transcribing && !recording,
    wave,
    on,
    reading,
    // read reads value aloud under key, or stops it if it is being read.
    read: (value: string, key: string) =>
      reading?.key === key ? stopPlayback() : void speak(value, key),
    // start opens the microphone; stop ends it, even while it opens (a
    // key held, then let go)
    start: () => void listen(),
    stop: () => {
      if (starting.current) stopAfterStart.current = true;
      else session.current?.end();
    },
    // cancel stops playback, discards any active or pending recording, and exits voice mode synchronously.
    cancel: () => {
      stopPlayback();
      cancelRecording();
      stopConversing();
    },
    // toggle turns the voice mode on (listening at once) or off.
    toggle: () => {
      // the last words of a dictation still being written out: they
      // would be dropped by a new listen (audit 21/12)
      if (!on && transcribing) return;
      const next = !on;
      conversing.current = next;
      setOn(next);
      if (next) void listen();
      else {
        stopPlayback();
        cancelRecording();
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
