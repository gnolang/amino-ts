/**
 * @gnolang/amino-ts/gno: schemas for every amino type of tm2, gno.land and
 * the gnovm (transactions and messages, accounts, blocks, votes, validators,
 * ABCI results, events, genesis, and the values, types and nodes a realm
 * stores), generated from the Go type information, plus helpers for addresses,
 * coins and sign bytes.
 */

import {
  Codec,
  type CodecOptions,
} from "../codec";
import {
  registerGnoTypes,
} from "./types.gen";

export {
  bech32Decode,
  bech32Encode,
} from "./bech32";
export {
  type BigFloatValue,
  formatBigFloat,
  parseBigFloat,
} from "./bigfloat";
export {
  ADDRESS_PREFIX,
  ADDRESS_SIZE,
  addressFromBech32,
  addressToBech32,
  type BalanceValue,
  BIGDEC_FLOAT_PREC,
  type BigdecValue,
  type CoinValue,
  formatBalance,
  formatBigdec,
  formatCoin,
  formatCoins,
  formatObjectID,
  formatParam,
  HASH_SIZE,
  MAX_COINS_COUNT,
  MAX_DENOM_LENGTH,
  type ObjectIDValue,
  type ParamValue,
  parseBalance,
  parseBigdec,
  parseCoin,
  parseCoins,
  parseObjectID,
  parseParam,
  validateDenom,
  type VestingScheduleValue,
} from "./reprs";
export {
  getSignaturePayload,
  getSignaturePayloadLegacy,
  SignDoc,
} from "./sign";
export {
  abci,
  auth,
  bank,
  bft,
  bitarray,
  chain,
  crypto,
  ed25519,
  gno,
  gnoland,
  merkle,
  multisig,
  params,
  registerGnoTypes,
  sdk,
  secp256k1,
  std,
  vm,
} from "./types.gen";

/** A codec with every tm2, gno.land and gnovm type registered under its Go type URL. */
export function gnoCodec(options?: CodecOptions): Codec {
  return registerGnoTypes(new Codec(options));
}
