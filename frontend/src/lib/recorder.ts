import { t } from "./i18n.svelte";

export interface RecordLevel {
  peak: number;
  maxPeakDb: number;
  speechSeconds: number;
  metered: boolean;
}

export interface RecordResult {
  data: string;
  duration: number;
  speechSeconds: number;
  maxPeakDb: number;
  loudDb: number;
  metered: boolean;
}

const toDb = (linear: number) => (linear > 1e-6 ? 20 * Math.log10(linear) : -120);

/** Microphone capture. The processing a call app would apply is switched off. */
export class Recorder {
  private stream: MediaStream | null = null;
  private context: AudioContext | null = null;
  private recorder: MediaRecorder | null = null;
  private chunks: Blob[] = [];
  private frame = 0;
  private startedAt = 0;
  private lastFrameAt = 0;
  private maxPeak = 0;
  private speechMs = 0;
  private rmsHistory: number[] = [];
  private metered = false;

  /** Input devices. Their names are known only after the microphone was allowed. */
  static async devices(): Promise<MediaDeviceInfo[]> {
    const all = (await navigator.mediaDevices?.enumerateDevices()) ?? [];
    return all.filter((d) => d.kind === "audioinput" && d.deviceId && d.label);
  }

  async start(options: { deviceId: string; autoGain: boolean }, onLevel: (level: RecordLevel) => void) {
    if (!navigator.mediaDevices?.getUserMedia) {
      throw new Error(t("The microphone is not available in this window.", "Bu pencerede mikrofon kullanılamıyor."));
    }
    this.stream = await navigator.mediaDevices.getUserMedia({
      audio: {
        echoCancellation: false,
        noiseSuppression: false,
        autoGainControl: options.autoGain,
        ...(options.deviceId ? { deviceId: { ideal: options.deviceId } } : {}),
      },
    });

    this.startedAt = performance.now();
    this.lastFrameAt = this.startedAt;
    this.maxPeak = 0;
    this.speechMs = 0;
    this.rmsHistory = [];
    this.metered = false;

    this.context = new AudioContext();
    // Not awaited: without a user action WebKit may never settle this, and the
    // meter is not worth holding up the recording for.
    this.context.resume().catch(() => {});
    const analyser = this.context.createAnalyser();
    analyser.fftSize = 1024;
    this.context.createMediaStreamSource(this.stream).connect(analyser);
    const samples = new Float32Array(analyser.fftSize);
    const meter = () => {
      const now = performance.now();
      const dt = Math.min(200, Math.max(0, now - this.lastFrameAt));
      this.lastFrameAt = now;

      analyser.getFloatTimeDomainData(samples);
      let peak = 0;
      let sumSq = 0;
      for (const s of samples) {
        const a = Math.abs(s);
        if (a > peak) peak = a;
        sumSq += s * s;
      }
      const rms = Math.sqrt(sumSq / samples.length);
      if (this.context?.state === "running") {
        this.metered = true;
        if (peak > this.maxPeak) this.maxPeak = peak;
        this.rmsHistory.push(rms);
        // -55 dBFS RMS (~0.0018) counts as audible speech activity even on quiet mics
        if (rms > 0.0018) this.speechMs += dt;
      }
      onLevel({
        peak,
        maxPeakDb: toDb(this.maxPeak),
        speechSeconds: this.speechMs / 1000,
        metered: this.metered,
      });
      this.frame = requestAnimationFrame(meter);
    };
    meter();

    this.chunks = [];
    this.recorder = new MediaRecorder(this.stream);
    this.recorder.ondataavailable = (e) => this.chunks.push(e.data);
    this.recorder.start();
  }

  /** Stops and returns the recording as base64 along with instant client-side audio metrics. */
  async stop(): Promise<RecordResult> {
    const recorder = this.recorder;
    const duration = this.startedAt ? (performance.now() - this.startedAt) / 1000 : 0;
    const speechSeconds = this.speechMs / 1000;
    const maxPeakDb = toDb(this.maxPeak);
    const metered = this.metered;
    let loudDb = -120;
    if (this.rmsHistory.length > 0) {
      const sorted = [...this.rmsHistory].sort((a, b) => a - b);
      const p90 = sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * 0.9))];
      loudDb = toDb(p90);
    }
    if (!recorder) {
      return { data: "", duration, speechSeconds, maxPeakDb, loudDb, metered };
    }
    await new Promise<void>((resolve) => {
      recorder.onstop = () => resolve();
      recorder.stop();
    });
    const blob = new Blob(this.chunks, { type: recorder.mimeType });
    this.release();
    const data = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).split(",")[1] ?? "");
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(blob);
    });
    return { data, duration, speechSeconds, maxPeakDb, loudDb, metered };
  }

  release() {
    cancelAnimationFrame(this.frame);
    this.stream?.getTracks().forEach((t) => t.stop());
    this.context?.close();
    this.stream = null;
    this.context = null;
    this.recorder = null;
  }
}
