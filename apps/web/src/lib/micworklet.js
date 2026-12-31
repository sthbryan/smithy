// Runs beside the page's audio: brings what the microphone hears to 16000 samples a second of 16 bits, and
// posts it about 20 times a second with its loudest sample (0 to 1). The page filters what is over 8 kHz before.
const RATE = 16000;
registerProcessor(
  "mic",
  class extends AudioWorkletProcessor {
    out = new Int16Array(RATE / 20);
    n = 0;
    at = 0; // where the next sample is, in samples of this block
    last = 0; // the end of the block before
    peak = 0;
    process([[x]]) {
      if (!x) return true;
      const step = sampleRate / RATE;
      for (; this.at <= x.length - 1; this.at += step) {
        const i = Math.floor(this.at);
        const a = i < 0 ? this.last : x[i];
        const v = Math.max(-1, Math.min(1, a + (x[Math.min(i + 1, x.length - 1)] - a) * (this.at - i)));
        this.out[this.n++] = v * 32767;
        this.peak = Math.max(this.peak, Math.abs(v));
        if (this.n < this.out.length) continue;
        this.port.postMessage({ pcm: this.out, peak: this.peak });
        this.out = new Int16Array(RATE / 20);
        this.n = this.peak = 0;
      }
      this.at -= x.length;
      this.last = x[x.length - 1];
      return true;
    }
  },
);
