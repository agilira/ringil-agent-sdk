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
// speechLevel: the least loudness of a voice; in a noisy room a voice is
// noiseRatio times the noise, never asked more than loudLevel
const speechLevel = 0.015;
const noiseRatio = 2.5;
const loudLevel = 0.1;
// openingTicks: a microphone opens with a thump, which is no voice
const openingTicks = 4;
// floorDrift: how quickly the noise floor rises during non-speech ticks
const floorDrift = 0.05;
// noiseTicks: a sound this long without a dip is the room's (15 s): one
// who talks takes a breath
const noiseTicks = 150;
// a dictation's piece ends at a pause this long after words, once it is
// minPieceMs long; the voice mode's turn at a silence of replySilenceMs
const pieceSilenceMs = 700;
const minPieceMs = 1500;
const replySilenceMs = 1400;

// player is the one element every voice is played by. WebKit (the window
// on Linux and macOS, Safari) refuses a sound that does not start from a
// click, and a reply is read seconds after it: an element played once in
// a click may play on its own from then on (22/12: the voice mode never
// answered in the window).
let player: HTMLAudioElement | null = null;
let unlocked = false;
let unlocking = false;

// silence is a WAV of a hundredth of a second of nothing, a blob: the
// page's policy plays no data: address.
function silence(): Blob {
  const n = 80;
  const v = new DataView(new ArrayBuffer(44 + n));
  const word = (at: number, x: string) =>
    [...x].forEach((c, i) => v.setUint8(at + i, c.charCodeAt(0)));
  word(0, "RIFF");
  v.setUint32(4, 36 + n, true);
  word(8, "WAVEfmt ");
  v.setUint32(16, 16, true);
  v.setUint16(20, 1, true); // PCM
  v.setUint16(22, 1, true); // one channel
  v.setUint32(24, 8000, true);
  v.setUint32(28, 8000, true);
  v.setUint16(32, 1, true);
  v.setUint16(34, 8, true);
  word(36, "data");
  v.setUint32(40, n, true);
  for (let i = 0; i < n; i++) v.setUint8(44 + i, 128);
  return new Blob([v.buffer], { type: "audio/wav" });
}

// unlockVoice lets the voice play later: called in the click itself.
export function unlockVoice() {
  player ??= new Audio();
  if (unlocked || unlocking) return;
  unlocking = true;
  const url = URL.createObjectURL(silence());
  player.src = url;
  player
    .play()
    .then(
      () => {
        unlocked = true;
      },
      () => {}, // a reply that cannot play says so itself
    )
    .finally(() => {
      unlocking = false;
      URL.revokeObjectURL(url);
    });
}

// Speaker reads aloud what it is fed, in order.
type Speaker = {
  feed: (more: string) => void;
  flush: () => void;
  end: () => void;
  ended: () => boolean;
  over: Promise<boolean>;
};

// Sound is audio on its way: what came so far, and more told of each piece
// and of the end; whole is all of it.
type Sound = {
  type: string;
  pieces: Uint8Array<ArrayBuffer>[];
  over: boolean;
  more: () => void;
  cancel: () => void;
  whole: Promise<Blob>;
};

// incoming reads r's audio at once, its turn come or not: one left unread
// would hold the model's answer until it is cut off.
function incoming(r: Response): Sound {
  const type = (r.headers.get("Content-Type") ?? "").split(";")[0];
  const sound: Sound = {
    type,
    pieces: [],
    over: false,
    more: () => {},
    cancel: () => {},
    whole: Promise.resolve(new Blob()),
  };
  if (!r.body) {
    sound.whole = r.blob().then((blob) => {
      sound.over = true;
      sound.more();
      return blob;
    });
    sound.whole.catch(() => {}); // told when it is played
    return sound;
  }
  const reader = r.body.getReader();
  sound.cancel = () => {
    void reader.cancel().catch(() => {});
  };
  const read = async () => {
    for (;;) {
      const x = await reader.read();
      if (x.done) break;
      sound.pieces.push(x.value);
      sound.more();
    }
    sound.over = true;
    sound.more();
    return new Blob(sound.pieces, { type });
  };
  sound.whole = read();
  sound.whole.catch(() => {}); // told when it is played
  return sound;
}

// streams: a type played while it comes (MP3, OpenRouter's voices).
const streams = (type: string) =>
  type === "audio/mpeg" &&
  typeof MediaSource !== "undefined" &&
  MediaSource.isTypeSupported(type);

// sourceOf feeds sound to a player as it comes.
function sourceOf(sound: Sound, fail: (e: unknown) => void): MediaSource {
  const source = new MediaSource();
  sound.whole.catch(fail);
  source.addEventListener(
    "sourceopen",
    () => {
      let next = 0;
      try {
        const buffer = source.addSourceBuffer(sound.type);
        const add = () => {
          if (buffer.updating || source.readyState !== "open") return;
          try {
            if (next < sound.pieces.length)
              buffer.appendBuffer(sound.pieces[next++]);
            else if (sound.over) source.endOfStream();
          } catch (e) {
            fail(e);
          }
        };
        buffer.addEventListener("updateend", add);
        sound.more = add;
        add();
      } catch (e) {
        fail(e);
      }
    },
    { once: true },
  );
  return source;
}

// The least characters read at once: a first sentence soon, then longer
// parts, which sound better; aheadParts are fetched before their turn.
const firstPart = 12;
const nextParts = 120;
const aheadParts = 2;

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
  // telling: the reply being read while it is written
  const telling = useRef<Speaker | null>(null);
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
  // speaker starts a reading: what is fed to it is read aloud from the
  // first sentence, the next ones fetched while it plays. over is true
  // once all was read, false when it was stopped or failed.
  function speaker(key: string): Speaker {
    stopPlayback();
    const seq = speakSeq.current;
    const live = () => speakSeq.current === seq;
    const abort = new AbortController();
    speakAbort.current = abort;
    if (mounted.current) setReading({ key, playing: false });
    const parts: { text: string; audio?: Promise<Sound> }[] = [];
    let written = "";
    let first = true;
    let ended = false;
    let wake = () => {};
    const fetchNext = () => {
      for (const p of parts.slice(0, aheadParts)) {
        if (p.audio) continue;
        p.audio = response("/v1/audio/speech", {
          method: "POST",
          signal: abort.signal,
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ text: p.text }),
        }).then((r) => incoming(r));
        p.audio.catch(() => {}); // told when its turn comes
      }
    };
    const push = (value: string) => {
      for (const text of speechParts(speakable(value), 4096)) {
        parts.push({ text });
        first = false;
      }
      if (!live()) return;
      fetchNext();
      wake();
    };
    const run = async () => {
      for (;;) {
        while (live() && !abort.signal.aborted && parts.length === 0 && !ended)
          await new Promise<void>((resolve) => {
            const onAbort = () => resolve();
            wake = () => {
              abort.signal.removeEventListener("abort", onAbort);
              resolve();
            };
            abort.signal.addEventListener("abort", onAbort, { once: true });
          });
        if (!live()) return false;
        const audio = parts[0]?.audio;
        if (!audio) return true;
        const sound = await audio;
        parts.shift();
        fetchNext();
        if (!live()) return false;
        await play(sound, abort.signal, () => {
          if (live() && mounted.current) setReading({ key, playing: true });
        });
      }
    };
    const over = run()
      .catch((e) => {
        if (!abort.signal.aborted) {
          abort.abort();
          stopConversing(e);
        }
        return false;
      })
      .finally(() => {
        if (live() && mounted.current) setReading(null);
      });
    return {
      feed: (more) => {
        written += more;
        for (;;) {
          const at = sentenceEnd(written, first ? firstPart : nextParts);
          if (at === 0) return;
          push(written.slice(0, at));
          written = written.slice(at);
        }
      },
      flush: () => {
        push(written);
        written = "";
      },
      end: () => {
        ended = true;
        wake();
      },
      ended: () => ended || !live(),
      over,
    };
  }
  // play plays one part to its end, or until it is stopped: while it
  // comes, where the browser can (22/12, Antonio: a pause before each).
  function play(sound: Sound, stop: AbortSignal, started: () => void) {
    let url = "";
    let failed = false;
    const a = (player ??= new Audio());
    playback.current = a;
    let onAbort = () => {};
    return new Promise<void>((resolve, reject) => {
      const fail = (e: unknown) => {
        failed = true;
        reject(e);
      };
      onAbort = () => {
        a.pause();
        resolve();
      };
      if (stop.aborted) {
        onAbort();
        return;
      }
      stop.addEventListener("abort", onAbort, { once: true });
      a.onended = () => resolve();
      a.onerror = () => fail(new Error(t("error")));
      const from = (x: Blob | MediaSource) => {
        if (stop.aborted) return;
        url = URL.createObjectURL(x);
        a.src = url;
        a.play().then(() => {
          unlocked = true;
          started();
        }, fail);
      };
      if (streams(sound.type)) from(sourceOf(sound, fail));
      else sound.whole.then(from, fail);
    }).finally(() => {
      stop.removeEventListener("abort", onAbort);
      a.onended = null;
      a.onerror = null;
      sound.more = () => {};
      if (stop.aborted || failed) {
        a.pause();
        a.removeAttribute?.("src");
        a.load?.();
        sound.cancel();
      }
      if (url) URL.revokeObjectURL(url);
    });
  }
  // speak reads a whole text aloud.
  function speak(value: string, key = ""): Promise<boolean> {
    const s = speaker(key);
    s.feed(value);
    s.flush();
    s.end();
    return s.over;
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
    const speaks = speechMeter();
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
        const now = performance.now();
        if (speaks(loudness(samples))) {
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
    read: (value: string, key: string) => {
      if (reading?.key === key) return stopPlayback();
      unlockVoice();
      void speak(value, key);
    },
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
    // saying reads a reply aloud while it is being written, in voice
    // mode (22/12, Antonio: it wrote everything, then read the last
    // paragraph only); pause is where a step begins: what was said until
    // there is read without waiting for more.
    saying: (more: string) => {
      if (!conversing.current || session.current || starting.current) return;
      if (!telling.current || telling.current.ended())
        telling.current = speaker("");
      telling.current.feed(more);
    },
    pause: () => {
      if (telling.current && !telling.current.ended()) telling.current.flush();
    },
    // afterReply waits for the reply to be read (all of it here, if none
    // was while it was written) and listens again, in voice mode.
    afterReply: async (text?: string) => {
      const s = telling.current;
      telling.current = null;
      if (!conversing.current) return;
      // a reply stopped by another read is not followed by listening:
      // it would cut that read off
      if (s) {
        s.flush();
        s.end();
        if (!(await s.over)) return;
      } else if (text && !(await speak(text))) return;
      if (conversing.current) void listen();
    },
  };
}

// loudness is the RMS of samples (128 is zero) around their own mean: a
// microphone may be off zero by itself, which is no sound (22/12: one at
// 0.031 in silence was taken for a voice, and the voice mode never
// answered).
export function loudness(samples: Uint8Array): number {
  const mean = samples.reduce((a, x) => a + x, 0) / samples.length;
  return (
    Math.sqrt(
      samples.reduce((a, x) => a + (x - mean) ** 2, 0) / samples.length,
    ) / 128
  );
}

// speechMeter says of each loudness, one a tick, whether it is a voice
// over the noise of the room. An asymmetric floor drops immediately to
// quieter samples and drifts up only during non-speech, so continuous
// normal-volume speech never raises the threshold above itself. A sound
// with no dip for noiseTicks is the new floor: a microphone silent as it
// opens, or a fan turned on, would be a voice for ever.
export function speechMeter(): (volume: number) => boolean {
  let floor: number | null = null;
  let ticks = 0;
  let voiced = 0; // ticks of voice in a row, and the quietest of them
  let quietest = Infinity;
  return (volume) => {
    if (++ticks <= openingTicks) return false;
    if (floor === null) floor = volume;
    const threshold = Math.max(
      speechLevel,
      Math.min(floor * noiseRatio, loudLevel),
    );
    if (volume < floor) floor = volume;
    else if (volume <= threshold) floor += (volume - floor) * floorDrift;
    if (volume <= threshold) {
      voiced = 0;
      quietest = Infinity;
      return false;
    }
    quietest = Math.min(quietest, volume);
    if (++voiced >= noiseTicks) {
      floor = quietest;
      voiced = 0;
      quietest = Infinity;
    }
    return true;
  };
}

// sentenceEnd is where the first part of text at least this long, of whole
// sentences, ends; 0 while there is none. A code block is never cut, and a
// number (3.5) or an address is no end: a space must follow.
export function sentenceEnd(text: string, least: number): number {
  const fences = [...text.matchAll(/^[ \t]*```.*$/gm)];
  const inCode = (at: number) => {
    const before = fences.filter((f) => f.index < at);
    const last = before[before.length - 1];
    return (
      before.length % 2 === 1 || (!!last && at <= last.index + last[0].length)
    );
  };
  for (const m of text.matchAll(/[.!?…:;]["'»”)*_]*\s+|\n+/g)) {
    const end = m.index + m[0].length;
    if (
      end >= least &&
      !inCode(end) &&
      !/(^|\s)\d+\.\s+$/.test(text.slice(Math.max(0, end - 12), end))
    )
      return end;
  }
  return 0;
}

// speakable is a reply as one would say it: no code, no Markdown marks.
export function speakable(text: string): string {
  return text
    .replace(/^[ \t]*```[\s\S]*?(^[ \t]*```[^\n]*$|$(?![\s\S]))/gm, "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/<?https?:\/\/([^\s/>)]+)[^\s>)]*>?/g, "$1")
    .replace(/^[ \t]*\|?[ \t:|-]*-{3,}[ \t:|-]*$/gm, "")
    .replace(/^[ \t]*(#{1,6}|>|[-*+])\s+/gm, "")
    .replace(/^[ \t]*\|(.*)\|[ \t]*$/gm, (_, row: string) =>
      row.replace(/\s*\|\s*/g, ", ").trim(),
    )
    .replace(/\*\*|__|~~|`/g, "")
    .replace(/(^|[\s("«])[*_](?=\S)|(\S)[*_](?=[\s.,;:!?)"»]|$)/gm, "$1$2")
    .trim();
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
