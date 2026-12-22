// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18n } from "../src/i18n";
import {
  loudness,
  sentenceEnd,
  speakable,
  speechMeter,
  speechParts,
  useVoice,
} from "../src/voice";

// Tell React 19 this test environment supports act().
(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

type FakeRecorder = {
  state: "inactive" | "recording";
  mimeType: string;
  ondataavailable: ((e: { data: Blob }) => void) | null;
  onstop: (() => void | Promise<void>) | null;
  start: ReturnType<typeof vi.fn>;
  stop: ReturnType<typeof vi.fn>;
};

describe("speechParts", () => {
  it("splits on whitespace boundaries without breaking surrogate pairs", () => {
    const emoji = "😀";
    expect(speechParts(`hello ${emoji} world`, 8)).toEqual([
      `hello ${emoji}`,
      "world",
    ]);
  });
});

describe("hearing a voice", () => {
  // samples of a sound this loud, off zero by dc, as a microphone gives
  const samples = (level: number, dc = 0) =>
    Uint8Array.from(
      { length: 64 },
      (_, i) => 128 + 128 * dc + (i % 2 ? 128 : -128) * level,
    );
  const hear = (levels: number[], dc = 0) => {
    const speaks = speechMeter();
    return levels.map((x) => speaks(loudness(samples(x, dc))));
  };
  const quiet = (n: number, x = 0) => Array<number>(n).fill(x);

  it("takes no microphone's offset or opening thump for a voice", () => {
    // measured 22/12 on a laptop: a thump, then 0.031 off zero in silence
    expect(hear([0.15, 0.024, ...quiet(40)], 0.031)).not.toContain(true);
  });
  it("hears a voice, and its end, over that offset and in a noisy room", () => {
    for (const [noise, voice] of [
      [0, 0.05],
      [0.03, 0.2],
    ]) {
      const got = hear(
        [...quiet(10, noise), ...quiet(20, voice), ...quiet(14, noise)],
        0.031,
      );
      expect(got.slice(10, 30)).not.toContain(false);
      expect(got.slice(30)).not.toContain(true);
    }
  });
  it("hears one who speaks loud from the start, without a pause", () => {
    expect(hear(quiet(100, 0.2)).slice(4)).not.toContain(false);
  });
  it("keeps hearing continuous normal-volume speech past 5 seconds", () => {
    const got = hear([
      ...quiet(10, 0.005),
      ...quiet(100, 0.06),
      ...quiet(14, 0.005),
    ]);
    expect(got.slice(10, 110)).not.toContain(false);
    expect(got.slice(110)).not.toContain(true);
  });
});

describe("a room's noise", () => {
  it("is no voice for ever, when the microphone opens silent", () => {
    const speaks = speechMeter();
    const got = [
      ...Array<number>(8).fill(0),
      ...Array<number>(400).fill(0.03),
    ].map((x) => speaks(x));
    expect(got.slice(170)).not.toContain(true);
  });
});

describe("a reply as it is said", () => {
  it("ends a part at a whole sentence, never in a number or in code", () => {
    expect(sentenceEnd("Ciao a te. Come", 5)).toBe(11);
    expect(sentenceEnd("Ciao a te. Come", 50)).toBe(0);
    expect(sentenceEnd("Costa 3.5 euro", 1)).toBe(0);
    expect(sentenceEnd("1. Apri", 1)).toBe(0);
    expect(sentenceEnd("Ecco:\n```js\na();\nb();\n", 1)).toBe(6);
    const code = "Ecco:\n```js\na();\n```\n";
    expect(sentenceEnd(code + "Poi", 10)).toBe(code.length);
    // a long text goes in parts, not whole
    expect(sentenceEnd("Una frase. Due frasi. Tre frasi. ", 12)).toBe(22);
  });
  it("says no code, marks or addresses", () => {
    expect(
      speakable(
        "## Titolo\n- **uno** e `due`\n```js\na();\n```\nVedi [qui](https://x.y/z). 3 * 4, snake_case",
      ).replace(/\n+/g, "|"),
    ).toBe("Titolo|uno e due|Vedi qui. 3 * 4, snake_case");
    expect(speakable("| a | b |\n|---|---|\n| 1 | 2 |")).toMatch(
      /^a, b\s+1, 2$/,
    );
  });
});

describe("useVoice regressions", () => {
  let recorders: FakeRecorder[];
  let fetchMock: ReturnType<typeof vi.fn>;
  let trackStop: ReturnType<typeof vi.fn>;
  // level: what the fake microphone hears (0 silence, 40 speech)
  let level = 0;

  function mount(
    onError: (w: string) => void,
    heard: (text: string, conversing: boolean) => void,
  ) {
    let apiRef!: ReturnType<typeof useVoice>;
    function Harness() {
      apiRef = useVoice(onError, heard);
      return null;
    }
    const el = document.createElement("div");
    document.body.appendChild(el);
    const root = createRoot(el);
    act(() => {
      root.render(
        <I18n.Provider value={{ language: "en", t: (k) => k }}>
          <Harness />
        </I18n.Provider>,
      );
    });
    return {
      get voice() {
        return apiRef;
      },
      unmount: () => {
        act(() => root.unmount());
        el.remove();
      },
    };
  }

  beforeEach(() => {
    recorders = [];
    level = 0;
    trackStop = vi.fn();
    fetchMock = vi.fn(async (url: string) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }
      return new Response(JSON.stringify({ text: "hello" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal(
      "MediaRecorder",
      class {
        state: "inactive" | "recording" = "inactive";
        mimeType = "audio/webm";
        ondataavailable: ((e: { data: Blob }) => void) | null = null;
        onstop: (() => void | Promise<void>) | null = null;
        start = vi.fn(() => {
          this.state = "recording";
        });
        stop = vi.fn(() => {
          this.state = "inactive";
          void this.onstop?.();
        });
        options?: { mimeType?: string };
        static isTypeSupported = (t: string) => t.startsWith("audio/webm");
        constructor(_ms: unknown, options?: { mimeType?: string }) {
          this.options = options;
          recorders.push(this);
        }
      },
    );
    vi.stubGlobal(
      "AudioContext",
      class {
        state = "running";
        resume = vi.fn();
        close = vi.fn();
        createAnalyser = () => ({
          fftSize: 32,
          getByteTimeDomainData: (arr: Uint8Array) =>
            arr.forEach((_, i) => (arr[i] = i % 2 ? 128 + level : 128 - level)),
        });
        createMediaStreamSource = () => ({ connect: vi.fn() });
      },
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("stops tracks and never starts recording if unmounted during getUserMedia", async () => {
    let resolveStream!: (s: MediaStream) => void;
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: () =>
          new Promise<MediaStream>((res) => {
            resolveStream = res;
          }),
      },
    });
    const h = mount(vi.fn(), vi.fn());
    await act(async () => {});
    act(() => {
      h.voice.start();
    });
    h.unmount();
    await act(async () => {
      resolveStream({
        getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
      } as never);
    });
    expect(trackStop).toHaveBeenCalledTimes(1);
    expect(recorders).toHaveLength(0);
    expect(
      fetchMock.mock.calls.some(([u]) =>
        String(u).includes("/v1/audio/transcriptions"),
      ),
    ).toBe(false);
  });

  it("discards audio without uploading when voice mode is toggled off", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const heard = vi.fn();
    const h = mount(vi.fn(), heard);
    await act(async () => {});
    await act(async () => {
      h.voice.toggle();
    });
    expect(recorders).toHaveLength(1);
    recorders[0].ondataavailable?.({
      data: new Blob(["abc"], { type: "audio/webm" }),
    });
    await act(async () => {
      h.voice.toggle();
    });
    expect(
      fetchMock.mock.calls.some(([u]) =>
        String(u).includes("/v1/audio/transcriptions"),
      ),
    ).toBe(false);
    expect(heard).not.toHaveBeenCalled();
    h.unmount();
  });

  it("says when nothing was recorded, and never uploads it", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const onError = vi.fn();
    const h = mount(onError, vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(
      fetchMock.mock.calls.some(([u]) =>
        String(u).includes("/v1/audio/transcriptions"),
      ),
    ).toBe(false);
    expect(onError).toHaveBeenCalledWith("recordingEmpty");
    // Opus asked first: WebKitGTK's own mp4 records nothing (21/12)
    expect(
      (recorders[0] as unknown as { options?: { mimeType?: string } }).options,
    ).toEqual({
      mimeType: "audio/webm;codecs=opus",
      audioBitsPerSecond: 32000,
    });
    // the models warmed as the microphone opened (21/12)
    expect(
      fetchMock.mock.calls.some(([u]) => String(u).endsWith("/v1/audio/warm")),
    ).toBe(true);
    h.unmount();
  });

  it("ignores whitespace-only transcriptions without calling heard", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    fetchMock.mockImplementation(async (url: string) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }
      return new Response(JSON.stringify({ text: "   " }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });
    const heard = vi.fn();
    const h = mount(vi.fn(), heard);
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    recorders[0].ondataavailable?.({
      data: new Blob(["abc"], { type: "audio/webm" }),
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(heard).not.toHaveBeenCalled();
    h.unmount();
  });

  it("says it is transcribing while what was said turns into text", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    let answer!: (r: Response) => void;
    fetchMock.mockImplementation(async (url: string) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.endsWith("/v1/audio/warm"))
        return new Response(null, { status: 204 });
      return new Promise<Response>((r) => (answer = r));
    });
    const heard = vi.fn();
    const h = mount(vi.fn(), heard);
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    expect(h.voice.transcribing).toBe(false);
    recorders[0].ondataavailable?.({
      data: new Blob(["abc"], { type: "audio/webm" }),
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(h.voice.recording).toBe(false);
    expect(h.voice.transcribing).toBe(true);
    await act(async () => {
      answer(
        new Response(JSON.stringify({ text: "ciao" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
    });
    expect(h.voice.transcribing).toBe(false);
    expect(heard).toHaveBeenCalledWith("ciao", false);
    h.unmount();
  });

  it("writes a dictation out in pieces at its pauses, given in order", async () => {
    vi.useFakeTimers({
      toFake: ["setInterval", "clearInterval", "performance"],
    });
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const answers: ((text: string) => void)[] = [];
    fetchMock.mockImplementation(async (url: string) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.endsWith("/v1/audio/warm"))
        return new Response(null, { status: 204 });
      return new Promise<Response>((r) =>
        answers.push((text) =>
          r(
            new Response(JSON.stringify({ text }), {
              status: 200,
              headers: { "Content-Type": "application/json" },
            }),
          ),
        ),
      );
    });
    const heard = vi.fn();
    const h = mount(vi.fn(), heard);
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    expect(h.voice.wave).not.toBeNull();
    // words, then a pause: the first piece goes while one goes on
    level = 40;
    recorders[0].ondataavailable?.({ data: new Blob(["uno"]) });
    await act(async () => {
      vi.advanceTimersByTime(1600);
    });
    level = 0;
    await act(async () => {
      vi.advanceTimersByTime(800);
    });
    expect(recorders).toHaveLength(2);
    expect(answers).toHaveLength(1);
    expect(h.voice.recording).toBe(true);
    expect(h.voice.transcribing).toBe(false); // no wheel while listening
    // more words, then stopped: the last piece
    level = 40;
    recorders[1].ondataavailable?.({ data: new Blob(["due"]) });
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(answers).toHaveLength(2);
    expect(h.voice.recording).toBe(false);
    expect(h.voice.transcribing).toBe(true);
    // the second written out first: still given after the first
    await act(async () => answers[1]("due"));
    expect(heard).not.toHaveBeenCalled();
    await act(async () => answers[0]("uno"));
    expect(heard.mock.calls).toEqual([
      ["uno", false],
      ["due", false],
    ]);
    expect(h.voice.transcribing).toBe(false);
    expect(trackStop).toHaveBeenCalled();
    h.unmount();
    vi.useRealTimers();
  });

  it("ends a dictation whose microphone is lost, never stuck on stop", async () => {
    let lost!: () => void;
    const track = {
      stop: trackStop,
      addEventListener: (_: string, f: () => void) => (lost = f),
    };
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [track],
            getAudioTracks: () => [track],
          }) as never,
      },
    });
    const h = mount(vi.fn(), vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    expect(h.voice.recording).toBe(true);
    // the browser stops the recorder itself, then the track ends
    recorders[0].ondataavailable?.({ data: new Blob(["abc"]) });
    await act(async () => {
      recorders[0].state = "inactive";
      void recorders[0].onstop?.();
    });
    await act(async () => lost());
    expect(h.voice.recording).toBe(false);
    expect(h.voice.wave).toBeNull();
    h.unmount();
  });

  it("exits voice mode and reports error when transcription fails", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    fetchMock.mockImplementation(async (url: string) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }
      return new Response(
        JSON.stringify({ error: { message: "transcription down" } }),
        {
          status: 502,
          headers: { "Content-Type": "application/json" },
        },
      );
    });
    const onError = vi.fn();
    const heard = vi.fn();
    const h = mount(onError, heard);
    await act(async () => {});
    await act(async () => {
      h.voice.toggle();
    });
    expect(h.voice.on).toBe(true);
    recorders[0].ondataavailable?.({
      data: new Blob(["abc"], { type: "audio/webm" }),
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(onError).toHaveBeenCalledTimes(1);
    expect(h.voice.on).toBe(false);
    expect(heard).not.toHaveBeenCalled();
    h.unmount();
  });

  it("aborts in-flight transcription and ignores late result when voice mode is toggled off", async () => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    let transcribeSignal: AbortSignal | undefined;
    let resolveTranscribe!: (r: Response) => void;
    fetchMock.mockImplementation(async (url: string, init?: RequestInit) => {
      if (url.endsWith("/v1/audio")) {
        return new Response(
          JSON.stringify({ transcribe: true, speech: true }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }
      transcribeSignal = init?.signal ?? undefined;
      return new Promise<Response>((res) => {
        resolveTranscribe = res;
      });
    });
    const onError = vi.fn();
    const heard = vi.fn();
    const h = mount(onError, heard);
    await act(async () => {});
    await act(async () => {
      h.voice.toggle();
    });
    recorders[0].ondataavailable?.({
      data: new Blob(["abc"], { type: "audio/webm" }),
    });
    await act(async () => {
      h.voice.stop();
    });
    expect(transcribeSignal).toBeDefined();
    expect(transcribeSignal?.aborted).toBe(false);
    await act(async () => {
      h.voice.toggle();
    });
    expect(transcribeSignal?.aborted).toBe(true);
    await act(async () => {
      resolveTranscribe(
        new Response(JSON.stringify({ text: "late" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
    });
    expect(heard).not.toHaveBeenCalled();
    expect(onError).not.toHaveBeenCalled();
    h.unmount();
  });

  it("ignores async onstop from a cancelled recording after a new recording starts", async () => {
    vi.stubGlobal(
      "MediaRecorder",
      class {
        state: "inactive" | "recording" = "inactive";
        mimeType = "audio/webm";
        ondataavailable: ((e: { data: Blob }) => void) | null = null;
        onstop: (() => void | Promise<void>) | null = null;
        start = vi.fn(() => {
          this.state = "recording";
        });
        stop = vi.fn(() => {
          this.state = "inactive";
        });
        static isTypeSupported = (t: string) => t.startsWith("audio/webm");
        constructor() {
          recorders.push(this);
        }
      },
    );
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const heard = vi.fn();
    const h = mount(vi.fn(), heard);
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    recorders[0].ondataavailable?.({
      data: new Blob(["old"], { type: "audio/webm" }),
    });
    act(() => {
      h.voice.cancel();
    });
    await act(async () => {
      h.voice.start();
    });
    expect(recorders).toHaveLength(2);
    await act(async () => {
      await recorders[0].onstop?.();
    });
    expect(
      fetchMock.mock.calls.some(([u]) =>
        String(u).includes("/v1/audio/transcriptions"),
      ),
    ).toBe(false);
    expect(heard).not.toHaveBeenCalled();
    h.unmount();
  });

  it("stops tracks and stays idle when AudioContext constructor throws", async () => {
    vi.stubGlobal(
      "AudioContext",
      class {
        constructor() {
          throw new Error("audio init failed");
        }
      },
    );
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const onError = vi.fn();
    const h = mount(onError, vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    expect(trackStop).toHaveBeenCalledTimes(1);
    expect(h.voice.recording).toBe(false);
    expect(onError).toHaveBeenCalledWith("audio init failed");
    h.unmount();
  });

  it("cleans up tracks and AudioContext without looping when MediaRecorder.start throws", async () => {
    vi.useFakeTimers({
      toFake: ["setInterval", "clearInterval", "performance"],
    });
    const closeSpy = vi.fn();
    vi.stubGlobal(
      "AudioContext",
      class {
        state = "running";
        resume = vi.fn();
        close = closeSpy;
        createAnalyser = () => ({
          fftSize: 32,
          getByteTimeDomainData: (arr: Uint8Array) =>
            arr.forEach((_, i) => (arr[i] = 128)),
        });
        createMediaStreamSource = () => ({ connect: vi.fn() });
      },
    );
    vi.stubGlobal(
      "MediaRecorder",
      class {
        state: "inactive" | "recording" = "inactive";
        mimeType = "audio/webm";
        ondataavailable: ((e: { data: Blob }) => void) | null = null;
        onstop: (() => void | Promise<void>) | null = null;
        onerror: (() => void) | null = null;
        start = vi.fn(() => {
          throw new Error("recorder start failed");
        });
        stop = vi.fn();
        static isTypeSupported = (t: string) => t.startsWith("audio/webm");
      },
    );
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const onError = vi.fn();
    const h = mount(onError, vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    expect(trackStop).toHaveBeenCalledTimes(1);
    expect(closeSpy).toHaveBeenCalledTimes(1);
    expect(h.voice.recording).toBe(false);
    expect(onError).toHaveBeenCalledWith("recorder start failed");
    await act(async () => {
      vi.advanceTimersByTime(500);
    });
    h.unmount();
    vi.useRealTimers();
  });

  it("synchronously closes AudioContext, stops tracks, clears interval, and exits voice mode on cancel", async () => {
    vi.useFakeTimers({
      toFake: ["setInterval", "clearInterval", "performance"],
    });
    const closeSpy = vi.fn();
    const readData = vi.fn((arr: Uint8Array) =>
      arr.forEach((_, i) => (arr[i] = 128)),
    );
    vi.stubGlobal(
      "AudioContext",
      class {
        state = "running";
        resume = vi.fn();
        close = closeSpy;
        createAnalyser = () => ({
          fftSize: 32,
          getByteTimeDomainData: readData,
        });
        createMediaStreamSource = () => ({ connect: vi.fn() });
      },
    );
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const h = mount(vi.fn(), vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.toggle();
    });
    expect(h.voice.on).toBe(true);
    expect(h.voice.recording).toBe(true);
    act(() => {
      h.voice.cancel();
    });
    expect(closeSpy).toHaveBeenCalledTimes(1);
    expect(trackStop).toHaveBeenCalledTimes(1);
    expect(h.voice.on).toBe(false);
    expect(h.voice.recording).toBe(false);
    readData.mockClear();
    await act(async () => {
      vi.advanceTimersByTime(500);
    });
    expect(readData).not.toHaveBeenCalled();
    h.unmount();
    vi.useRealTimers();
  });

  it("cleans up and reports error once when starting the next piece fails during cut", async () => {
    vi.useFakeTimers({
      toFake: ["setInterval", "clearInterval", "performance"],
    });
    const closeSpy = vi.fn();
    vi.stubGlobal(
      "AudioContext",
      class {
        state = "running";
        resume = vi.fn();
        close = closeSpy;
        createAnalyser = () => ({
          fftSize: 32,
          getByteTimeDomainData: (arr: Uint8Array) =>
            arr.forEach((_, i) => (arr[i] = i % 2 ? 128 + level : 128 - level)),
        });
        createMediaStreamSource = () => ({ connect: vi.fn() });
      },
    );
    let count = 0;
    vi.stubGlobal(
      "MediaRecorder",
      class {
        state: "inactive" | "recording" = "inactive";
        mimeType = "audio/webm";
        ondataavailable: ((e: { data: Blob }) => void) | null = null;
        onstop: (() => void | Promise<void>) | null = null;
        onerror: (() => void) | null = null;
        start = vi.fn(() => {
          if (++count === 2) throw new Error("second piece failed");
          this.state = "recording";
        });
        stop = vi.fn(() => {
          this.state = "inactive";
          void this.onstop?.();
        });
        static isTypeSupported = (t: string) => t.startsWith("audio/webm");
        constructor() {
          recorders.push(this);
        }
      },
    );
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: async () =>
          ({
            getTracks: () => [{ stop: trackStop, addEventListener: () => {} }],
          }) as never,
      },
    });
    const onError = vi.fn();
    const h = mount(onError, vi.fn());
    await act(async () => {});
    await act(async () => {
      h.voice.start();
    });
    level = 40;
    recorders[0].ondataavailable?.({ data: new Blob(["uno"]) });
    await act(async () => {
      vi.advanceTimersByTime(1600);
    });
    level = 0;
    await act(async () => {
      vi.advanceTimersByTime(800);
    });
    expect(onError).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenCalledWith("second piece failed");
    expect(h.voice.recording).toBe(false);
    expect(closeSpy).toHaveBeenCalledTimes(1);
    await act(async () => {
      vi.advanceTimersByTime(1000);
    });
    expect(onError).toHaveBeenCalledTimes(1);
    h.unmount();
    vi.useRealTimers();
  });

  it("reads a reply while it is written, every part in order, then listens", async () => {
    const said: string[] = [];
    const players: { onended?: () => void }[] = [];
    vi.stubGlobal(
      "Audio",
      class {
        src = "";
        onended?: () => void;
        pause() {}
        play() {
          players.push(this);
          return Promise.resolve();
        }
      },
    );
    const plain = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (url: string, o?: RequestInit) => {
      if (!url.endsWith("/audio/speech")) return plain(url, o);
      said.push(JSON.parse(String(o!.body)).text);
      return new Response(new Blob(["x"]));
    });
    const h = mount(vi.fn(), vi.fn());
    await vi.waitFor(() => expect(h.voice.audio.speech).toBe(true));
    act(() => h.voice.toggle());
    await vi.waitFor(() => expect(h.voice.recording).toBe(true));
    recorders[0].ondataavailable?.({
      data: new Blob(["x"]),
    });
    await act(async () => h.voice.stop());
    await vi.waitFor(() => expect(h.voice.recording).toBe(false));
    level = 0;
    await act(async () => {
      h.voice.saying("Prima frase intera. Sec");
    });
    // read before the reply is over
    await vi.waitFor(() => expect(said).toEqual(["Prima frase intera."]));
    await act(async () => {
      h.voice.saying("onda");
      h.voice.pause();
      h.voice.saying("Fine.");
    });
    const before = recorders.length;
    let over: Promise<void>;
    act(() => {
      over = h.voice.afterReply("Fine.");
    });
    const heardParts = players.length;
    for (let n = heardParts; n <= heardParts + 2; n++) {
      await vi.waitFor(() => expect(players.length).toBeGreaterThanOrEqual(n));
      expect(recorders.length).toBe(before); // not listening to itself
      await act(async () => players[players.length - 1].onended?.());
    }
    await act(async () => over);
    expect(said).toEqual(["Prima frase intera.", "Seconda", "Fine."]);
    await vi.waitFor(() => expect(recorders.length).toBe(before + 1));
    h.unmount();
  });

  it("cleans up the shared player when playback is stopped", async () => {
    vi.resetModules();
    const { useVoice: freshUseVoice } = await import("../src/voice");
    const { I18n: FreshI18n } = await import("../src/i18n");
    const pause = vi.fn();
    const removeAttribute = vi.fn();
    const load = vi.fn();
    const created: {
      onended: (() => void) | null;
      onerror: (() => void) | null;
    }[] = [];
    vi.stubGlobal(
      "Audio",
      class {
        src = "";
        onended: (() => void) | null = null;
        onerror: (() => void) | null = null;
        constructor() {
          created.push(this);
        }
        pause = pause;
        removeAttribute = removeAttribute;
        load = load;
        play() {
          return Promise.resolve();
        }
      },
    );
    const plain = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (url: string, o?: RequestInit) => {
      if (!url.endsWith("/audio/speech")) return plain(url, o);
      return new Response(new Blob(["x"]), {
        headers: { "Content-Type": "audio/wav" },
      });
    });
    const onError = vi.fn();
    let voice!: ReturnType<typeof freshUseVoice>;
    function Probe() {
      voice = freshUseVoice(onError, vi.fn());
      return null;
    }
    const el = document.createElement("div");
    const root = createRoot(el);
    act(() => {
      root.render(
        <FreshI18n.Provider value={{ language: "en", t: (k) => k }}>
          <Probe />
        </FreshI18n.Provider>,
      );
    });
    await vi.waitFor(() => expect(voice.audio.speech).toBe(true));
    act(() => voice.read("Ciao mondo.", "k1"));
    await vi.waitFor(() => expect(voice.reading?.playing).toBe(true));
    act(() => voice.read("Ciao mondo.", "k1"));
    await vi.waitFor(() => expect(created[0]?.onended).toBeNull());
    expect(pause).toHaveBeenCalled();
    expect(created[0]?.onerror).toBeNull();
    expect(removeAttribute).toHaveBeenCalledWith("src");
    expect(load).toHaveBeenCalled();
    expect(onError).not.toHaveBeenCalled();
    act(() => root.unmount());
  });
});
