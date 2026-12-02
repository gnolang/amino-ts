/**
 * The parts of Go's `math/big.Float` that gnovm's `BigdecValue` reaches when it
 * is encoded and decoded: `Float.Text('p', 0)` and `big.ParseFloat(s, 0, prec,
 * big.ToNearestEven)`, with the same rounding, so a decoded value is the one a
 * gno node holds.
 */

import {
  AminoError,
} from "../errors";

/**
 * A `big.Float`: `±mant × 2^exp` exactly, or an infinity. A zero has `mant` 0n
 * and keeps its sign, as in Go.
 */
export interface BigFloatValue {
  neg: boolean
  mant: bigint
  exp: number
  inf?: boolean
}

const MAX_EXP = 2147483647n;
const MIN_EXP = -2147483648n;
const INT64_MAX = 2n ** 63n - 1n;
const INT64_MIN = -(2n ** 63n);

// Go's Float: 0.mant × 2^exp with the top bit of mant set, at a precision.
type Num
  = | {
    form: "finite"
    mant: bigint
    exp: bigint
  }
  | {
    form: "zero" | "inf"
  };

const bitLen = (v: bigint) => (v === 0n ? 0 : v.toString(2).length);

/** `Float.setExpAndRound`: round `mant` (with Go exponent `exp`) to `prec` bits, to nearest even. */
function round(mant: bigint, exp: bigint, prec: number, sticky: boolean): Num {
  if (exp < MIN_EXP) {
    return {
      form: "zero",
    };
  }
  if (exp > MAX_EXP) {
    return {
      form: "inf",
    };
  }
  const drop = bitLen(mant) - prec;
  if (drop > 0) {
    const half = 1n << BigInt(drop - 1);
    const rest = mant & ((half << 1n) - 1n);
    mant >>= BigInt(drop);
    if (rest > half || (rest === half && (sticky || (mant & 1n) === 1n))) {
      mant += 1n;
      if (bitLen(mant) > prec) {
        if (exp >= MAX_EXP) {
          return {
            form: "inf",
          };
        }
        mant >>= 1n;
        exp += 1n;
      }
    }
  }
  return {
    form: "finite",
    mant,
    exp,
  };
}

/** `Float.Mul` of two positive numbers, at `prec`. Neither is zero. */
function mul(x: Num, y: Num, prec: number): Num {
  if (x.form !== "finite" || y.form !== "finite") {
    return {
      form: "inf",
    };
  }
  const mant = x.mant * y.mant;
  return round(mant, x.exp + y.exp - BigInt(bitLen(x.mant) + bitLen(y.mant) - bitLen(mant)), prec, false);
}

/** `Float.Quo` of a finite positive number by a positive one, at `prec`. */
function quo(x: Num & {
  form: "finite"
}, y: Num, prec: number): Num {
  if (y.form !== "finite") {
    return {
      form: "zero",
    };
  }
  // Enough quotient bits to hold the rounding bit; the remainder is the sticky bit.
  const shift = Math.max(0, prec + 2 + bitLen(y.mant) - bitLen(x.mant));
  const num = x.mant << BigInt(shift);
  const q = num / y.mant;
  const exp = x.exp - y.exp - BigInt(bitLen(x.mant) - bitLen(y.mant) + shift - bitLen(q));
  return round(q, exp, prec, num % y.mant !== 0n);
}

const fromInt = (v: bigint): Num => ({
  form: "finite",
  mant: v,
  exp: BigInt(bitLen(v)),
});

/** `Float.pow5`: 5^n at `prec`, by squaring a factor that carries 64 more bits. */
function pow5(n: bigint, prec: number): Num {
  const TAB = 27n; // Go's table holds 5^0 to 5^27, all exact
  if (n <= TAB) return fromInt(5n ** n);
  let z = fromInt(5n ** TAB);
  let f = fromInt(5n);
  for (n -= TAB; n > 0n; n >>= 1n) {
    if (n & 1n) z = mul(z, f, prec);
    f = mul(f, f, prec + 64);
  }
  return z;
}

const DIGITS: Record<number, string> = {
  2: "[01]",
  8: "[0-7]",
  10: "[0-9]",
  16: "[0-9a-fA-F]",
};
const PREFIX: Record<string, number> = {
  b: 2,
  o: 8,
  x: 16,
};
const BITS_PER_DIGIT: Record<number, bigint> = {
  2: 1n,
  8: 3n,
  16: 4n,
};

// Go's number syntax with base 0: `_` only directly after a digit or the base
// prefix and before a digit. A hexadecimal mantissa swallows `e`, so only `p`
// can start its exponent.
const NUMBER_RE = Object.fromEntries([2, 8, 10, 16].map((base) => {
  const d = DIGITS[base];
  const digits = `${d}(?:_?${d})*`;
  const int = base === 10 ? `(?:${digits})?` : `(?:_?${digits})?`;
  const exp = `(?:[${base === 16 ? "" : "eE"}pP][+-]?[0-9](?:_?[0-9])*)?`;
  return [base, new RegExp(`^(${int})(?:\\.(${`(?:${digits})?`}))?(${exp})$`)];
})) as Record<number, RegExp>;

function parseDigits(s: string, base: number): bigint {
  if (s === "") return 0n;
  return BigInt((base === 10 ? "" : base === 16 ? "0x" : base === 8 ? "0o" : "0b") + s);
}

/** `big.ParseFloat(s, 0, prec, big.ToNearestEven)`. */
export function parseBigFloat(s: string, prec: number): BigFloatValue {
  const fail = (): never => {
    throw new AminoError(`invalid big.Float: ${JSON.stringify(s)}`);
  };
  const inf = /^([+-]?)[Ii]nf$/.exec(s);
  if (inf) {
    return {
      neg: inf[1] === "-",
      mant: 0n,
      exp: 0,
      inf: true,
    };
  }
  const neg = s.startsWith("-");
  let body = neg || s.startsWith("+") ? s.slice(1) : s;
  let base = 10;
  if (/^0[bBoOxX]/.test(body)) {
    base = PREFIX[body[1].toLowerCase()];
    body = body.slice(2);
  }
  const m = NUMBER_RE[base].exec(body);
  if (!m) return fail();
  const int = m[1].replace(/_/g, "");
  const frac = (m[2] ?? "").replace(/_/g, "");
  if (int.length + frac.length === 0) return fail();
  let exp = 0n;
  let expBase = 10;
  if (m[3] !== "") {
    expBase = m[3][0] === "p" || m[3][0] === "P" ? 2 : 10;
    exp = BigInt(m[3].slice(1).replace(/_/g, "").replace(/^\+/, ""));
    if (exp < INT64_MIN || exp > INT64_MAX) return fail();
  }
  const mant = parseDigits(int + frac, base);
  if (mant === 0n) {
    return {
      neg,
      mant: 0n,
      exp: 0,
    };
  }

  // The value is mant × base^-len(frac) × expBase^exp: powers of 2 and of 5.
  let exp2 = BigInt(bitLen(mant));
  let exp5 = 0n;
  const point = -BigInt(frac.length);
  if (base === 10) {
    exp5 = point;
    exp2 += point;
  }
  else {
    exp2 += point * BITS_PER_DIGIT[base];
  }
  if (expBase === 10) exp5 += exp;
  exp2 += exp;
  if (exp2 < MIN_EXP || exp2 > MAX_EXP) return fail();

  const z: Num & {
    form: "finite"
  } = {
    form: "finite",
    mant,
    exp: exp2,
  };
  let res: Num;
  if (exp5 === 0n) res = round(z.mant, z.exp, prec, false);
  else if (exp5 < 0n) res = quo(z, pow5(-exp5, prec + 64), prec);
  else res = mul(z, pow5(exp5, prec + 64), prec);

  if (res.form !== "finite") {
    return {
      neg,
      mant: 0n,
      exp: 0,
      ...(res.form === "inf"
        ? {
          inf: true,
        }
        : {
        }),
    };
  }
  // Odd mantissa: the one form of each value.
  let odd = res.mant;
  let shift = 0;
  while ((odd & 0xffffffffn) === 0n) {
    odd >>= 32n;
    shift += 32;
  }
  while ((odd & 1n) === 0n) {
    odd >>= 1n;
    shift += 1;
  }
  return {
    neg,
    mant: odd,
    exp: Number(res.exp) - bitLen(res.mant) + shift,
  };
}

/** `Float.Text('p', 0)`: `0x.<hex mantissa>p<exponent>`, the mantissa in [0.5, 1). */
export function formatBigFloat(f: BigFloatValue): string {
  const sign = f.neg ? "-" : "";
  if (f.inf) return f.neg ? "-Inf" : "+Inf";
  if (typeof f.mant !== "bigint" || f.mant < 0n) throw new AminoError("big.Float: mant must be a non-negative bigint");
  if (f.mant === 0n) return `${sign}0`;
  const bits = bitLen(f.mant);
  const exp = BigInt(bits) + BigInt(f.exp);
  if (!Number.isInteger(f.exp) || exp < MIN_EXP || exp > MAX_EXP) throw new AminoError(`big.Float: exponent ${f.exp} out of range`);
  const hex = (f.mant << BigInt((4 - bits % 4) % 4)).toString(16).replace(/0+$/, "");
  return `${sign}0x.${hex}p${exp >= 0n ? "+" : ""}${exp}`;
}
