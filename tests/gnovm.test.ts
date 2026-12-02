/** The gnovm types that are encoded as strings: what the Go fixtures cannot show, the encoding of values built here. */

import {
  describe,
  expect,
  it,
} from "vitest";

import {
  type Infer,
} from "../src";
import {
  formatBigdec,
  formatBigFloat,
  formatObjectID,
  gno,
  gnoCodec,
  parseBigdec,
  parseBigFloat,
  parseObjectID,
} from "../src/gno";

const cdc = gnoCodec();

describe("BigdecValue", () => {
  it("writes a fraction in lowest terms, as big.Rat holds it", () => {
    expect(formatBigdec({
      form: "rat",
      num: 6n,
      den: -4n,
    })).toBe("-3/2");
    expect(formatBigdec({
      form: "rat",
      num: 10n,
      den: 5n,
    })).toBe("2");
    expect(() => formatBigdec({
      form: "rat",
      num: 1n,
      den: 0n,
    })).toThrow(/division by zero/);
  });

  it("writes a float whatever the mantissa's trailing zeros", () => {
    const three = {
      neg: false,
      mant: 3n,
      exp: 0,
    };
    expect(formatBigFloat(three)).toBe("0x.cp+2");
    expect(formatBigFloat({
      neg: true,
      mant: 12n,
      exp: -2,
    })).toBe("-0x.cp+2");
    expect(parseBigFloat("0x.cp+2", 512)).toEqual(three);
    expect(parseBigdec("f:1.5")).toEqual({
      form: "float",
      neg: false,
      mant: 3n,
      exp: -1,
    });
  });

  it("rounds to the precision asked for", () => {
    expect(parseBigFloat("0.1", 4)).toEqual({
      neg: false,
      mant: 13n,
      exp: -7,
    });
    expect(() => formatBigFloat({
      neg: false,
      mant: 1n,
      exp: 2 ** 31,
    })).toThrow(/out of range/);
  });
});

describe("ObjectID", () => {
  it("round-trips", () => {
    const oid = parseObjectID("000102030405060708090a0b0c0d0e0f10111213:7");
    expect(oid.newTime).toBe(7n);
    expect(formatObjectID(oid)).toBe("000102030405060708090a0b0c0d0e0f10111213:7");
  });
});

describe("TypedValue", () => {
  it("holds an untyped constant", () => {
    const tv: Infer<typeof gno.TypedValue> = {
      t: {
        typeUrl: "/gno.PrimitiveType",
        value: 2048n,
      },
      v: {
        typeUrl: "/gno.BigintValue",
        value: -12345678901234567890n,
      },
      n: new Uint8Array(8),
    };
    const json = cdc.marshalJSON(gno.TypedValue, tv);
    expect(json).toBe("{\"T\":{\"@type\":\"/gno.PrimitiveType\",\"value\":\"2048\"},\"V\":{\"@type\":\"/gno.BigintValue\",\"value\":\"-12345678901234567890\"}}");
    expect(cdc.unmarshal(gno.TypedValue, cdc.marshal(gno.TypedValue, tv))).toEqual(tv);
  });

  it("keeps a map's entries in order and refuses a nil one", () => {
    const item = (n: number) => ({
      key: {
        t: null,
        v: null,
        n: Uint8Array.of(n, 0, 0, 0, 0, 0, 0, 0),
      },
      value: {
        t: null,
        v: null,
        n: new Uint8Array(8),
      },
    });
    const ml = {
      list: [item(2), item(1)],
    };
    expect(cdc.unmarshal(gno.MapList, cdc.marshal(gno.MapList, ml))).toEqual(ml);
    expect(cdc.marshalJSON(gno.MapList, {
      list: null,
    } as never)).toBe("{\"List\":[]}");
    expect(() => cdc.unmarshalJSON(gno.MapList, "{\"List\":[null]}")).toThrow(/nil item/);
  });
});
