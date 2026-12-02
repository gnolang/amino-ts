---
"@gnolang/amino-ts": minor
---

Add the gnovm types (`gnovm/pkg/gnolang`) under the `gno` namespace of `@gnolang/amino-ts/gno`: typed values, the object, map, struct, function and package values a realm stores, types, and AST nodes, all registered by `gnoCodec()` under their `/gno.*` type URLs. `BigintValue`, `BigdecValue`, `ObjectID`, `ValueHash`, `PkgID` and `MapList` decode and encode through the same string forms as Go.
