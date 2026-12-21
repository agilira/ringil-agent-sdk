import { useEffect, useRef } from "react";

// VoiceWave is the voice as it is heard, while the microphone listens: a
// hairline in the placeholder's colour that moves with the voice itself,
// frame by frame (its loudness and its pitches), flat in a silence; never
// a roll going by (21/12, Antonio: a watermark, elegant, as the
// placeholder; it follows the real voice).
export function VoiceWave({ analyser }: { analyser: AnalyserNode }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const el = canvas.current;
    const g = el?.getContext("2d");
    if (!el || !g) return;
    analyser.smoothingTimeConstant = 0.7;
    const freq = new Uint8Array(analyser.frequencyBinCount);
    // the voice's own band, 80 Hz to 4 kHz, in points across the line
    const hz = analyser.context.sampleRate / analyser.fftSize;
    const low = Math.max(1, Math.floor(80 / hz));
    const high = Math.min(freq.length - 1, Math.ceil(4000 / hz));
    const points = 40;
    const shown = new Float32Array(points);
    let frame = 0;
    const draw = () => {
      frame = requestAnimationFrame(draw);
      const ratio = window.devicePixelRatio || 1;
      const w = el.clientWidth;
      const h = el.clientHeight;
      if (!w || !h) return;
      if (el.width !== Math.round(w * ratio)) el.width = Math.round(w * ratio);
      if (el.height !== Math.round(h * ratio))
        el.height = Math.round(h * ratio);
      analyser.getByteFrequencyData(freq);
      for (let i = 0; i < points; i++) {
        // the band of this point, the low pitches given more room
        const a = Math.floor(low * (high / low) ** (i / points));
        const b = Math.max(
          a + 1,
          Math.floor(low * (high / low) ** ((i + 1) / points)),
        );
        let sum = 0;
        for (let k = a; k < b; k++) sum += freq[k];
        const target = (sum / (b - a) / 255) ** 1.6;
        // a quick rise, a softer fall: it moves as the voice does
        const k = target > shown[i] ? 0.6 : 0.25;
        shown[i] += (target - shown[i]) * k;
      }
      g.setTransform(ratio, 0, 0, ratio, 0, 0);
      g.clearRect(0, 0, w, h);
      g.strokeStyle = getComputedStyle(el).color;
      g.lineWidth = 1.25;
      g.lineCap = "round";
      g.lineJoin = "round";
      const mid = h / 2;
      const line = (flip: number, alpha: number) => {
        g.globalAlpha = alpha;
        g.beginPath();
        let px = 0;
        let py = mid;
        g.moveTo(px, py);
        for (let i = 0; i <= points; i++) {
          const x = (i / points) * w;
          // gone to nothing at both ends
          const taper = Math.sin((Math.PI * i) / points);
          const v = i < points ? shown[i] : 0;
          const y = mid + (i % 2 ? 1 : -1) * flip * v * taper * (mid - 1.5);
          g.quadraticCurveTo(px, py, (px + x) / 2, (py + y) / 2);
          px = x;
          py = y;
        }
        g.lineTo(w, mid);
        g.stroke();
      };
      line(1, 0.9);
      line(-0.6, 0.4);
    };
    frame = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(frame);
  }, [analyser]);
  return <canvas ref={canvas} className="voice-wave" aria-hidden="true" />;
}
