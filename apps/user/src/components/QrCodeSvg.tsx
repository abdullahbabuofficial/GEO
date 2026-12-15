import { useMemo } from 'react';

/**
 * Pure TypeScript ISO/IEC 18004 QR Code encoder (Byte mode, Versions 1–10, ECC Level M)
 * with GF(256) Reed-Solomon error correction and 8-mask penalty selection.
 * Zero external dependencies.
 */

interface VersionSpec {
  version: number;
  ecPerBlock: number;
  blocks: readonly (readonly [count: number, dataCodewords: number])[];
  alignment: readonly number[];
}

// ISO/IEC 18004 Table 9 (ECC Level M) & Annex E alignment coordinates, versions 1..10.
const VERSION_SPECS: readonly VersionSpec[] = [
  { version: 1, ecPerBlock: 10, blocks: [[1, 16]], alignment: [] },
  { version: 2, ecPerBlock: 16, blocks: [[1, 28]], alignment: [6, 18] },
  { version: 3, ecPerBlock: 26, blocks: [[1, 44]], alignment: [6, 22] },
  { version: 4, ecPerBlock: 18, blocks: [[2, 32]], alignment: [6, 26] },
  { version: 5, ecPerBlock: 24, blocks: [[2, 43]], alignment: [6, 30] },
  { version: 6, ecPerBlock: 16, blocks: [[4, 27]], alignment: [6, 34] },
  { version: 7, ecPerBlock: 18, blocks: [[4, 31]], alignment: [6, 22, 38] },
  { version: 8, ecPerBlock: 22, blocks: [[2, 38], [2, 39]], alignment: [6, 24, 42] },
  { version: 9, ecPerBlock: 22, blocks: [[3, 36], [2, 37]], alignment: [6, 26, 46] },
  { version: 10, ecPerBlock: 26, blocks: [[4, 43], [1, 44]], alignment: [6, 28, 50] },
];

// GF(256) tables with primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11d)
const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);
(() => {
  let x = 1;
  for (let i = 0; i < 255; i += 1) {
    GF_EXP[i] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11d;
  }
  for (let i = 255; i < 512; i += 1) {
    GF_EXP[i] = GF_EXP[i - 255];
  }
})();

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0;
  return GF_EXP[GF_LOG[a] + GF_LOG[b]];
}

function rsGeneratorPoly(degree: number): Uint8Array {
  let poly = new Uint8Array([1]);
  for (let i = 0; i < degree; i += 1) {
    const next = new Uint8Array(poly.length + 1);
    const factor = GF_EXP[i];
    for (let j = 0; j < poly.length; j += 1) {
      next[j] ^= poly[j];
      next[j + 1] ^= gfMul(poly[j], factor);
    }
    poly = next;
  }
  return poly;
}

function rsComputeEcc(data: Uint8Array, ecCount: number): Uint8Array {
  const gen = rsGeneratorPoly(ecCount);
  const rem = new Uint8Array(ecCount);
  for (let i = 0; i < data.length; i += 1) {
    const factor = data[i] ^ rem[0];
    rem.copyWithin(0, 1);
    rem[ecCount - 1] = 0;
    if (factor !== 0) {
      for (let j = 0; j < ecCount; j += 1) {
        rem[j] ^= gfMul(gen[j + 1], factor);
      }
    }
  }
  return rem;
}

function totalDataCodewords(spec: VersionSpec): number {
  return spec.blocks.reduce((sum, [count, size]) => sum + count * size, 0);
}

function selectVersion(byteLen: number): VersionSpec {
  for (const spec of VERSION_SPECS) {
    const countBits = spec.version >= 10 ? 16 : 8;
    const capacityBits = totalDataCodewords(spec) * 8;
    if (4 + countBits + byteLen * 8 <= capacityBits) {
      return spec;
    }
  }
  throw new Error('QR payload exceeds supported version 10 capacity');
}

function encodeDataCodewords(bytes: Uint8Array, spec: VersionSpec): Uint8Array {
  const dataCapacity = totalDataCodewords(spec);
  const bits: number[] = [];
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i -= 1) {
      bits.push((val >>> i) & 1);
    }
  };

  // Byte mode indicator (0100) + character count indicator
  pushBits(0b0100, 4);
  pushBits(bytes.length, spec.version >= 10 ? 16 : 8);
  for (let i = 0; i < bytes.length; i += 1) {
    pushBits(bytes[i], 8);
  }

  // Terminator (up to 4 zero bits)
  const capBits = dataCapacity * 8;
  const termLen = Math.min(4, capBits - bits.length);
  for (let i = 0; i < termLen; i += 1) bits.push(0);

  // Pad to byte boundary
  while (bits.length % 8 !== 0) bits.push(0);

  const codewords = new Uint8Array(dataCapacity);
  let byteIdx = 0;
  for (let i = 0; i < bits.length; i += 8) {
    let b = 0;
    for (let j = 0; j < 8; j += 1) {
      b = (b << 1) | bits[i + j];
    }
    codewords[byteIdx] = b;
    byteIdx += 1;
  }

  // Alternate pad codewords 0xEC, 0x11
  let padToggle = 0;
  while (byteIdx < dataCapacity) {
    codewords[byteIdx] = padToggle === 0 ? 0xec : 0x11;
    padToggle ^= 1;
    byteIdx += 1;
  }

  return codewords;
}

function buildFinalCodewords(dataCodewords: Uint8Array, spec: VersionSpec): Uint8Array {
  const dataBlocks: Uint8Array[] = [];
  const ecBlocks: Uint8Array[] = [];
  let offset = 0;
  let maxDataLen = 0;

  for (const [count, blockLen] of spec.blocks) {
    for (let i = 0; i < count; i += 1) {
      const slice = dataCodewords.slice(offset, offset + blockLen);
      offset += blockLen;
      dataBlocks.push(slice);
      ecBlocks.push(rsComputeEcc(slice, spec.ecPerBlock));
      if (blockLen > maxDataLen) maxDataLen = blockLen;
    }
  }

  const totalLen = dataCodewords.length + ecBlocks.length * spec.ecPerBlock;
  const out = new Uint8Array(totalLen);
  let pos = 0;

  for (let i = 0; i < maxDataLen; i += 1) {
    for (const block of dataBlocks) {
      if (i < block.length) {
        out[pos] = block[i];
        pos += 1;
      }
    }
  }
  for (let i = 0; i < spec.ecPerBlock; i += 1) {
    for (const block of ecBlocks) {
      out[pos] = block[i];
      pos += 1;
    }
  }

  return out;
}

function formatBitsForMask(mask: number): number {
  // ECC Level M = 00
  const data = (0b00 << 3) | (mask & 0b111);
  let rem = data << 10;
  for (let i = 14; i >= 10; i -= 1) {
    if ((rem >>> i) & 1) {
      rem ^= 0x537 << (i - 10);
    }
  }
  return ((data << 10) | rem) ^ 0x5412;
}

function versionInfoBits(version: number): number {
  let rem = version << 12;
  for (let i = 17; i >= 12; i -= 1) {
    if ((rem >>> i) & 1) {
      rem ^= 0x1f25 << (i - 12);
    }
  }
  return (version << 12) | rem;
}

function maskCondition(mask: number, r: number, c: number): boolean {
  switch (mask) {
    case 0:
      return (r + c) % 2 === 0;
    case 1:
      return r % 2 === 0;
    case 2:
      return c % 3 === 0;
    case 3:
      return (r + c) % 3 === 0;
    case 4:
      return (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0;
    case 5:
      return ((r * c) % 2) + ((r * c) % 3) === 0;
    case 6:
      return (((r * c) % 2) + ((r * c) % 3)) % 2 === 0;
    case 7:
      return (((r + c) % 2) + ((r * c) % 3)) % 2 === 0;
    default:
      return false;
  }
}

function evaluatePenalty(modules: Uint8Array, size: number): number {
  let penalty = 0;
  const at = (r: number, c: number) => modules[r * size + c];

  // Rule 1: adjacent modules in row/col of same color
  for (let r = 0; r < size; r += 1) {
    let runColor = at(r, 0);
    let runLen = 1;
    for (let c = 1; c < size; c += 1) {
      const cur = at(r, c);
      if (cur === runColor) {
        runLen += 1;
      } else {
        if (runLen >= 5) penalty += 3 + (runLen - 5);
        runColor = cur;
        runLen = 1;
      }
    }
    if (runLen >= 5) penalty += 3 + (runLen - 5);
  }
  for (let c = 0; c < size; c += 1) {
    let runColor = at(0, c);
    let runLen = 1;
    for (let r = 1; r < size; r += 1) {
      const cur = at(r, c);
      if (cur === runColor) {
        runLen += 1;
      } else {
        if (runLen >= 5) penalty += 3 + (runLen - 5);
        runColor = cur;
        runLen = 1;
      }
    }
    if (runLen >= 5) penalty += 3 + (runLen - 5);
  }

  // Rule 2: 2x2 blocks of same color
  for (let r = 0; r < size - 1; r += 1) {
    for (let c = 0; c < size - 1; c += 1) {
      const v = at(r, c);
      if (v === at(r, c + 1) && v === at(r + 1, c) && v === at(r + 1, c + 1)) {
        penalty += 3;
      }
    }
  }

  // Rule 3: finder-like 1:1:3:1:1 patterns
  const matchFinder = (arr: number[], start: number): boolean => {
    const p1 = [1, 0, 1, 1, 1, 0, 1, 0, 0, 0, 0];
    const p2 = [0, 0, 0, 0, 1, 0, 1, 1, 1, 0, 1];
    let ok1 = true;
    let ok2 = true;
    for (let k = 0; k < 11; k += 1) {
      if (arr[start + k] !== p1[k]) ok1 = false;
      if (arr[start + k] !== p2[k]) ok2 = false;
    }
    return ok1 || ok2;
  };
  const line = new Array<number>(size);
  for (let r = 0; r < size; r += 1) {
    for (let c = 0; c < size; c += 1) line[c] = at(r, c);
    for (let c = 0; c <= size - 11; c += 1) {
      if (matchFinder(line, c)) penalty += 40;
    }
  }
  for (let c = 0; c < size; c += 1) {
    for (let r = 0; r < size; r += 1) line[r] = at(r, c);
    for (let r = 0; r <= size - 11; r += 1) {
      if (matchFinder(line, r)) penalty += 40;
    }
  }

  // Rule 4: balance of dark vs light modules
  let dark = 0;
  for (let i = 0; i < modules.length; i += 1) dark += modules[i];
  const pct = (dark * 100) / modules.length;
  const k = Math.floor(Math.abs(pct - 50) / 5);
  penalty += k * 10;

  return penalty;
}

export interface QrMatrix {
  size: number;
  modules: Uint8Array;
}

export function encodeQrMatrix(text: string): QrMatrix {
  const bytes = new TextEncoder().encode(text);
  const spec = selectVersion(bytes.length);
  const size = 17 + spec.version * 4;
  const dataCodewords = encodeDataCodewords(bytes, spec);
  const finalCodewords = buildFinalCodewords(dataCodewords, spec);

  const base = new Uint8Array(size * size);
  const isFunction = new Uint8Array(size * size);

  const setFunc = (r: number, c: number, dark: boolean) => {
    if (r < 0 || r >= size || c < 0 || c >= size) return;
    base[r * size + c] = dark ? 1 : 0;
    isFunction[r * size + c] = 1;
  };

  // Finder patterns + 1-module white separator
  const drawFinder = (top: number, left: number) => {
    for (let dr = -1; dr <= 7; dr += 1) {
      for (let dc = -1; dc <= 7; dc += 1) {
        const r = top + dr;
        const c = left + dc;
        if (r < 0 || r >= size || c < 0 || c >= size) continue;
        const inOuter = dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6;
        const dist = Math.max(Math.abs(dr - 3), Math.abs(dc - 3));
        setFunc(r, c, inOuter && (dist === 3 || dist <= 1));
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);

  // Timing patterns
  for (let i = 8; i < size - 8; i += 1) {
    setFunc(6, i, i % 2 === 0);
    setFunc(i, 6, i % 2 === 0);
  }

  // Alignment patterns
  const centers = spec.alignment;
  for (let i = 0; i < centers.length; i += 1) {
    for (let j = 0; j < centers.length; j += 1) {
      const cr = centers[i];
      const cc = centers[j];
      // Skip corners overlapping the three finder patterns
      if (
        (i === 0 && j === 0) ||
        (i === 0 && j === centers.length - 1) ||
        (i === centers.length - 1 && j === 0)
      ) {
        continue;
      }
      for (let dr = -2; dr <= 2; dr += 1) {
        for (let dc = -2; dc <= 2; dc += 1) {
          const dist = Math.max(Math.abs(dr), Math.abs(dc));
          setFunc(cr + dr, cc + dc, dist === 2 || dist === 0);
        }
      }
    }
  }

  // Dark module
  setFunc(size - 8, 8, true);

  // Reserve format info areas
  for (let i = 0; i <= 8; i += 1) {
    if (i !== 6) {
      setFunc(8, i, false);
      setFunc(i, 8, false);
    }
  }
  for (let i = 0; i < 8; i += 1) {
    setFunc(8, size - 1 - i, false);
  }
  for (let i = 0; i < 7; i += 1) {
    setFunc(size - 1 - i, 8, false);
  }

  // Version info areas (version >= 7)
  if (spec.version >= 7) {
    const vBits = versionInfoBits(spec.version);
    for (let i = 0; i < 18; i += 1) {
      const dark = ((vBits >>> i) & 1) === 1;
      const a = Math.floor(i / 3);
      const b = size - 11 + (i % 3);
      setFunc(b, a, dark);
      setFunc(a, b, dark);
    }
  }

  // Place data bits in upward/downward 2-column zig-zag
  let bitIdx = 0;
  const totalBits = finalCodewords.length * 8;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    const upward = ((right + 1) & 2) === 0;
    for (let step = 0; step < size; step += 1) {
      const r = upward ? size - 1 - step : step;
      for (let dx = 0; dx < 2; dx += 1) {
        const c = right - dx;
        const idx = r * size + c;
        if (isFunction[idx]) continue;
        let bit = 0;
        if (bitIdx < totalBits) {
          bit = (finalCodewords[bitIdx >>> 3] >>> (7 - (bitIdx & 7))) & 1;
        }
        base[idx] = bit;
        bitIdx += 1;
      }
    }
  }

  const writeFormat = (grid: Uint8Array, mask: number) => {
    const fmt = formatBitsForMask(mask);
    const bit = (pos: number) => (fmt >>> pos) & 1;

    // Top-left horizontal (row 8) & vertical (col 8)
    const row8Cols = [0, 1, 2, 3, 4, 5, 7, 8];
    for (let i = 0; i < 8; i += 1) {
      grid[8 * size + row8Cols[i]] = bit(14 - i);
    }
    const col8Rows = [7, 5, 4, 3, 2, 1, 0];
    for (let i = 0; i < 7; i += 1) {
      grid[col8Rows[i] * size + 8] = bit(6 - i);
    }

    // Bottom-left vertical (col 8) & top-right horizontal (row 8)
    for (let i = 0; i < 7; i += 1) {
      grid[(size - 1 - i) * size + 8] = bit(14 - i);
    }
    for (let i = 0; i < 8; i += 1) {
      grid[8 * size + (size - 8 + i)] = bit(7 - i);
    }
  };

  // Pick the lowest-penalty mask out of 0..7
  let bestModules: Uint8Array | null = null;
  let bestPenalty = Number.POSITIVE_INFINITY;

  for (let mask = 0; mask < 8; mask += 1) {
    const candidate = new Uint8Array(base);
    for (let r = 0; r < size; r += 1) {
      for (let c = 0; c < size; c += 1) {
        const idx = r * size + c;
        if (!isFunction[idx] && maskCondition(mask, r, c)) {
          candidate[idx] ^= 1;
        }
      }
    }
    writeFormat(candidate, mask);
    const score = evaluatePenalty(candidate, size);
    if (score < bestPenalty) {
      bestPenalty = score;
      bestModules = candidate;
    }
  }

  return { size, modules: bestModules ?? base };
}

export interface QrCodeSvgProps {
  value: string;
  size?: number;
  label?: string;
  className?: string;
}

export function QrCodeSvg({
  value,
  size = 192,
  label = 'Enrollment QR code',
  className,
}: QrCodeSvgProps) {
  const rendered = useMemo(() => {
    if (!value) return null;
    try {
      const { size: dim, modules } = encodeQrMatrix(value);
      const quiet = 4;
      const viewDim = dim + quiet * 2;
      const cmds: string[] = [];
      for (let r = 0; r < dim; r += 1) {
        for (let c = 0; c < dim; c += 1) {
          if (modules[r * dim + c] === 1) {
            cmds.push(`M${c + quiet},${r + quiet}h1v1h-1z`);
          }
        }
      }
      return { viewDim, path: cmds.join('') };
    } catch {
      return null;
    }
  }, [value]);

  if (!rendered) return null;

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width={size}
      height={size}
      viewBox={`0 0 ${rendered.viewDim} ${rendered.viewDim}`}
      shapeRendering="crispEdges"
      role="img"
      aria-label={label}
      className={className}
    >
      <rect width={rendered.viewDim} height={rendered.viewDim} fill="#ffffff" />
      <path d={rendered.path} fill="#080d18" />
    </svg>
  );
}
