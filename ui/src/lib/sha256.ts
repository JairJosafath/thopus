// SHA-256 of a text, at once: the browser's own answers later, and only on a page served over HTTPS or localhost.
// It names things the operator named the same way (model/approvalOutlook.ts); it keeps no secret.

const primes: number[] = []
for (let n = 2; primes.length < 64; n++) if (primes.every((p) => n % p)) primes.push(n)
/** The first 32 bits of the fraction of x. */
const fraction = (x: number) => ((x - Math.floor(x)) * 2 ** 32) | 0
const K = primes.map((p) => fraction(Math.cbrt(p)))
const START = primes.slice(0, 8).map((p) => fraction(Math.sqrt(p)))

const turn = (x: number, n: number) => (x >>> n) | (x << (32 - n))

/** The digest of the text's UTF-8 bytes, in hex. */
export function sha256(text: string): string {
  const bytes = new TextEncoder().encode(text)
  const data = new DataView(new ArrayBuffer(Math.ceil((bytes.length + 9) / 64) * 64))
  bytes.forEach((b, i) => data.setUint8(i, b))
  data.setUint8(bytes.length, 0x80)
  data.setUint32(data.byteLength - 4, bytes.length * 8)
  const hash = [...START]
  const w = new Array<number>(64)
  for (let at = 0; at < data.byteLength; at += 64) {
    for (let i = 0; i < 64; i++) {
      if (i < 16) {
        w[i] = data.getInt32(at + i * 4)
        continue
      }
      const [a, b] = [w[i - 15], w[i - 2]]
      const s0 = turn(a, 7) ^ turn(a, 18) ^ (a >>> 3)
      const s1 = turn(b, 17) ^ turn(b, 19) ^ (b >>> 10)
      w[i] = (w[i - 16] + s0 + w[i - 7] + s1) | 0
    }
    let [a, b, c, d, e, f, g, h] = hash
    for (let i = 0; i < 64; i++) {
      const t1 = (h + (turn(e, 6) ^ turn(e, 11) ^ turn(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0
      const t2 = ((turn(a, 2) ^ turn(a, 13) ^ turn(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))) | 0
      ;[a, b, c, d, e, f, g, h] = [(t1 + t2) | 0, a, b, c, (d + t1) | 0, e, f, g]
    }
    ;[a, b, c, d, e, f, g, h].forEach((v, i) => (hash[i] = (hash[i] + v) | 0))
  }
  return hash.map((v) => (v >>> 0).toString(16).padStart(8, '0')).join('')
}
