package main

// Fixtures for the real tm2, gno.land and gnovm types shipped in src/gno.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"math/rand"
	"reflect"
	"sort"
	"strings"

	fuzz "github.com/google/gofuzz"

	"github.com/gnolang/amino-ts/gen/gnotypes"
	"github.com/gnolang/gno/gno.land/pkg/gnoland"
	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/gnolang/gno/tm2/pkg/amino"
	"github.com/gnolang/gno/tm2/pkg/crypto"
	"github.com/gnolang/gno/tm2/pkg/sdk/bank"
	"github.com/gnolang/gno/tm2/pkg/sdk/params"
	"github.com/gnolang/gno/tm2/pkg/std"
)

type gnoType struct {
	url string
	rt  reflect.Type
}

func gnoTypes() []gnoType {
	var out []gnoType
	for _, ns := range gnotypes.Namespaces {
		for _, typ := range ns.Package.Types {
			if gnotypes.Excluded[ns.Name+"."+typ.Type.Name()] {
				continue
			}
			out = append(out, gnoType{ns.Package.TypeURLForType(typ.Type), typ.Type})
		}
	}
	return out
}

var gnoDenoms = []string{"ugnot", "atom", "/gno.land/r/demo/foo:bar", "ibc/abc"}

func randGnoCoin(c fuzz.Continue) std.Coin {
	if c.Intn(5) == 0 {
		return std.Coin{}
	}
	return std.Coin{Denom: gnoDenoms[c.Intn(len(gnoDenoms))], Amount: c.Int63n(1e15) + 1}
}

func randGnoCoins(c fuzz.Continue) std.Coins {
	if c.Intn(3) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var cs std.Coins
	for i := c.Intn(3) + 1; i > 0; i-- {
		coin := randGnoCoin(c)
		if coin.Denom == "" || seen[coin.Denom] {
			continue
		}
		seen[coin.Denom] = true
		cs = append(cs, coin)
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].Denom < cs[j].Denom })
	return cs
}

func randBigInt(c fuzz.Continue) *big.Int {
	switch c.Intn(5) {
	case 0:
		return big.NewInt(0)
	case 1:
		return big.NewInt(c.Int63() - c.Int63())
	default:
		b := make([]byte, c.Intn(40))
		c.Read(b)
		v := new(big.Int).SetBytes(b)
		if c.RandBool() {
			v.Neg(v)
		}
		return v
	}
}

func randBigFloat(c fuzz.Continue) *big.Float {
	f := new(big.Float).SetPrec(gnolang.BigdecFloatPrec)
	switch c.Intn(6) {
	case 0: // zero, of either sign
		if c.RandBool() {
			f.Neg(f)
		}
	case 1:
		f.SetInf(c.RandBool())
	case 2:
		f.SetFloat64(c.NormFloat64() * 1e6)
	case 3: // not exactly representable: rounded to the precision
		f.SetRat(big.NewRat(c.Int63()-c.Int63(), c.Int63()+1))
	default:
		f.SetInt(randBigInt(c))
		f.SetMantExp(f, c.Intn(4000)-2000)
	}
	return f
}

var gnoFuzzFuncs = []any{
	func(v *gnolang.BigintValue, c fuzz.Continue) {
		v.V = nil // the zero value, which Go encodes as "<nil>"
		if c.Intn(8) != 0 {
			v.V = randBigInt(c)
		}
	},
	func(v *gnolang.BigdecValue, c fuzz.Continue) {
		*v = gnolang.BigdecValue{}
		switch c.Intn(7) {
		case 0:
		case 1, 2, 3:
			den := randBigInt(c)
			if den.Sign() == 0 {
				den.SetInt64(1)
			}
			v.V = new(big.Rat).SetFrac(randBigInt(c), den)
		default:
			v.F = randBigFloat(c)
		}
	},
	// A well-formed list; fillInterfaces sets the keys and values.
	func(ml *gnolang.MapList, c fuzz.Continue) {
		*ml = gnolang.MapList{}
		for i := c.Intn(4); i > 0; i-- {
			item := &gnolang.MapListItem{Prev: ml.Tail}
			c.Read(item.Key.N[:])
			if c.RandBool() {
				c.Read(item.Value.N[:])
			}
			if ml.Head == nil {
				ml.Head = item
			} else {
				ml.Tail.Next = item
			}
			ml.Tail = item
			ml.Size++
		}
	},
	func(coin *std.Coin, c fuzz.Continue) { *coin = randGnoCoin(c) },
	func(cs *std.Coins, c fuzz.Continue) { *cs = randGnoCoins(c) },
	func(p *params.Param, c fuzz.Continue) {
		key := "p" + fmt.Sprint(c.Intn(100))
		switch c.Intn(6) {
		case 0:
			*p = params.NewParam(key, randString(c))
		case 1:
			*p = params.NewParam(key, c.Int63()-c.Int63())
		case 2:
			*p = params.NewParam(key, c.Uint64())
		case 3:
			*p = params.NewParam(key, c.RandBool())
		case 4:
			b := make([]byte, c.Intn(5))
			c.Read(b)
			*p = params.NewParam(key, b)
		default:
			*p = params.NewParam(key, []string{"a", "", "b c"}[:c.Intn(4)])
		}
	},
	func(b *gnoland.Balance, c fuzz.Continue) {
		c.Fuzz(&b.Address)
		b.Amount = randGnoCoins(c)
		if c.Intn(2) == 0 {
			v := &std.VestingSchedule{OriginalVesting: randGnoCoins(c), StartTime: c.Int63n(1e10), EndTime: c.Int63n(1e10)}
			if c.RandBool() {
				v.Type = std.VestingDelayed
			}
			b.Vesting = v
		} else {
			b.Vesting = nil
		}
	},
}

// concreteFor returns registered types that can be stored in an interface.
func concreteFor(iface reflect.Type, all []gnoType) []reflect.Type {
	var out []reflect.Type
	for _, g := range all {
		if g.rt.Implements(iface) || reflect.PointerTo(g.rt).Implements(iface) {
			out = append(out, g.rt)
		}
	}
	return out
}

// fillInterfaces sets nil interface values (which gofuzz leaves alone) to
// fuzzed registered concrete values.
func fillInterfaces(v reflect.Value, f *fuzz.Fuzzer, r *rand.Rand, all []gnoType, depth int) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fillInterfaces(v.Elem(), f, r, all, depth)
		}
	case reflect.Struct:
		if ml, ok := v.Interface().(gnolang.MapList); ok {
			// A doubly linked list: walk it once.
			for item := ml.Head; item != nil; item = item.Next {
				fillInterfaces(reflect.ValueOf(&item.Key), f, r, all, depth)
				fillInterfaces(reflect.ValueOf(&item.Value), f, r, all, depth)
			}
			return
		}
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() {
				fillInterfaces(v.Field(i), f, r, all, depth)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			fillInterfaces(v.Index(i), f, r, all, depth)
		}
	case reflect.Interface:
		if !v.IsNil() || depth > 3 || r.Intn(4) == 0 || !v.CanSet() {
			return
		}
		var cands []reflect.Type
		if v.Type().NumMethod() == 0 {
			cands = []reflect.Type{reflect.TypeOf(int64(0)), reflect.TypeOf(""), reflect.TypeOf([]byte(nil))}
		} else {
			cands = concreteFor(v.Type(), all)
		}
		if len(cands) == 0 {
			return
		}
		ct := cands[r.Intn(len(cands))]
		cv := reflect.New(ct)
		safeFuzz(f, cv)
		fillInterfaces(cv.Elem(), f, r, all, depth+1)
		if cv.Type().Implements(v.Type()) && !ct.Implements(v.Type()) {
			v.Set(cv)
		} else {
			v.Set(cv.Elem())
		}
	}
}

// GnoFixtures holds cases for the real types, keyed by type URL.
type GnoFixtures struct {
	Cases   []Case   `json:"cases"`
	Decodes []Decode `json:"decodes"`
}

func gnoCases() GnoFixtures {
	all := gnoTypes()
	// The generic fuzz funcs, minus those that put gen/ test types into interfaces.
	var funcs []any
	for _, fn := range fuzzFuncs {
		switch fn.(type) {
		case func(*Iface, fuzz.Continue), func(*any, fuzz.Continue):
		default:
			funcs = append(funcs, fn)
		}
	}
	funcs = append(funcs, gnoFuzzFuncs...)
	f := fuzz.NewWithSeed(7).NilChance(0.2).NumElements(0, 2).MaxDepth(5).Funcs(funcs...)
	r := rand.New(rand.NewSource(7))
	var fx GnoFixtures
	for _, g := range all {
		var valid [][]byte
		for i := 0; i < 12; i++ {
			v := reflect.New(g.rt)
			safeFuzz(f, v)
			fillInterfaces(v.Elem(), f, r, all, 0)
			c := record(g.url, v.Interface())
			fx.Cases = append(fx.Cases, c)
			if c.Bin != nil {
				bz, _ := hex.DecodeString(*c.Bin)
				valid = append(valid, bz)
			}
		}
		fx.Cases = append(fx.Cases, record(g.url, reflect.New(g.rt).Interface()))
		for i := 0; i < 6 && len(valid) > 0; i++ {
			fx.Decodes = append(fx.Decodes, decodeBin(g.url, reflect.New(g.rt).Interface(), mutate(r, valid[r.Intn(len(valid))])))
		}
	}
	fx.Decodes = append(fx.Decodes, gnoReprDecodes()...)
	fx.Decodes = append(fx.Decodes, gnoAliasDecodes()...)
	return fx
}

// safeFuzz fuzzes *ptr, falling back to field by field for structs holding
// something gofuzz cannot handle (a nil interface{} in a nested type).
func safeFuzz(f *fuzz.Fuzzer, ptr reflect.Value) {
	ok := func() (ok bool) {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		f.Fuzz(ptr.Interface())
		return true
	}()
	if ok {
		return
	}
	v := ptr.Elem()
	v.Set(reflect.Zero(v.Type()))
	if v.Kind() == reflect.Struct {
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() {
				safeFuzz(f, v.Field(i).Addr())
			}
		}
	}
}

// gnoReprDecodes feeds specific strings to the gnovm types that are encoded
// as one: each goes through the type's UnmarshalAmino.
func gnoReprDecodes() []Decode {
	var ds []Decode
	add := func(proto any, inputs ...string) {
		url := gnolang.Package.TypeURLForType(reflect.TypeOf(proto).Elem())
		for _, in := range inputs {
			js, _ := json.Marshal(in)
			ds = append(ds, decodeJSON(url, proto, string(js)))
		}
	}
	add(&gnolang.BigintValue{},
		"", "0", "-0", "+7", "-7", "00", "017", "-017", "08", "0x1F", "0X_ff", "0xg", "0x", "0b101", "0b2", "0o17", "0O8",
		"1_000", "_1", "1_", "1__0", "0_7", "0_", "1e3", "1.0", " 1", "1 ", "--1", "+-1", "<nil>", "١",
		"123456789012345678901234567890123456789012345678901234567890", "-0x_dead_beef")
	add(&gnolang.BigdecValue{},
		"", "0", "-0", "007", "-12", "1/2", "2/4", "-6/3", "6/-3", "0/5", "-0/5", "1/0", "1/", "/1", "1/2/3", "010/3", "1/010",
		"08/3", "1/08", "1.5", "1e3", "+1", "1_0", "0x10", "-", "--1", "1-", " 1", "12345678901234567890123456789/7",
		// float form
		"f:", "f:0", "f:-0", "f:+0", "f:0x0p+00", "f:Inf", "f:+Inf", "f:-Inf", "f:inf", "f:-inf", "f:INF", "f:NaN", "f:Infinity",
		"f:1", "f:-1", "f:+1", "f:1.5", "f:.5", "f:5.", "f:.", "f:0.", "f:00.10", "f:0x.8p+1", "f:-0x.cp-3", "f:0X1.8P1",
		"f:0x1", "f:0x", "f:0x.", "f:0x_1", "f:0x1_", "f:0x1__0", "f:0x1.", "f:0x1p", "f:0x1p+", "f:0x1p1_0", "f:0x1p_1", "f:0x1p1_",
		"f:0x1e5", "f:0x1e+5", "f:0b1.01", "f:0b1e3", "f:0b1p3", "f:0b2", "f:0o7.4", "f:0o17e1", "f:0o8", "f:017", "f:08",
		"f:1_000.000_1", "f:1_.5", "f:1._5", "f:_1", "f:1_", "f:1e5", "f:1E-5", "f:1e+05", "f:1e", "f:1e+", "f:1e5.0", "f:1p4", "f:1.25p-2",
		"f:1 ", "f: 1", "f:1e5x", "f:1..2", "f:--1", "f:0.1", "f:0.3", "f:-0.7", "f:1e-1", "f:1e23", "f:1e100", "f:1e-100", "f:123456789e-300",
		"f:3.14159265358979323846264338327950288419716939937510582097494459230781640628620899862803482534211706798214808651328230664709384460955058223172535940812848111745028410270193852110555964462294895493038196",
		"f:1e27", "f:1e28", "f:1e-27", "f:1e-28", "f:1e55", "f:1e-55", "f:9.999999999999999999999e4000", "f:7e-4000", "f:1e400000", "f:1e-400000",
		"f:0x1p2147483646", "f:0x1p2147483647", "f:0x.8p2147483647", "f:0x.8p2147483648", "f:0x1p-2147483649", "f:0x1p-2147483650", "f:0x.8p-2147483648",
		"f:1e646456992", "f:1e646456993", "f:1e646456994", "f:1e-646456993", "f:1e-646456994", "f:1e2000000000", "f:1e-2000000000", "f:5e2147483647",
		"f:1e9223372036854775807", "f:1e9223372036854775808", "f:0e9223372036854775808", "f:0e99", "f:-0e-99", "f:0.1e-9223372036854775808",
		"f:0xffffffffffffffffp2147483000")
	// Around the 512th mantissa bit: ties to even, a sticky bit, and a carry out of the mantissa.
	z, f := strings.Repeat("0", 127), strings.Repeat("f", 127)
	add(&gnolang.BigdecValue{},
		"f:0x1."+z+"1", "f:0x1."+z+"3", "f:0x1."+z+"10001", "f:0x1."+z+"08", "f:0x1."+z+"18", "f:-0x1."+z+"3",
		"f:0x1."+f+"f", "f:0x1."+f+"e", "f:0x1."+f+"fp2147483646", "f:0x1."+f+"fp2147483645", "f:0x1."+f+"ep2147483646",
		"f:1"+strings.Repeat("0", 400)+"1", "f:0."+strings.Repeat("0", 400)+"1", "f:"+strings.Repeat("9", 155), "f:"+strings.Repeat("9", 154)+"e-200")
	// Decimal exponents: the power of five is itself rounded, in steps.
	for _, e := range []string{"29", "64", "129", "300", "1000", "4097", "30000", "123456", "999999", "7654321", "87654321", "400000000", "646456000"} {
		add(&gnolang.BigdecValue{}, "f:7e"+e, "f:3e-"+e, "f:1.0000000000000000000000000000000000000000000000001e"+e, "f:-9.87654321e-"+e)
	}
	hash := "000102030405060708090a0b0c0d0e0f10111213"
	hashes := []string{"", hash, "000102030405060708090A0B0C0D0E0F10111213", "00", "0", "0g", hash[:38], hash + "14", hash + "1", hash + "zz", "zz" + hash, " " + hash}
	add(&gnolang.ValueHash{}, hashes...)
	add(&gnolang.ObjectID{},
		"", ":", hash, hash+":", hash+":1", hash+":1:2", ":1", "00:7", hash+"14:1", "0g:1", hash+":0", hash+":-1", hash+":+1", hash+":-0",
		hash+":9223372036854775807", hash+":9223372036854775808", hash+":-9223372036854775808", hash+":-9223372036854775809",
		hash+":18446744073709551615", hash+":1_0", hash+":0x10", hash+":1.0", hash+": 1", hash+":007")
	// A realm's ID is a PkgID.
	for _, h := range hashes {
		js, _ := json.Marshal(map[string]string{"ID": h, "Path": "gno.land/r/x", "Time": "1", "Deposit": "0", "Storage": "0"})
		ds = append(ds, decodeJSON("/gno.Realm", &gnolang.Realm{}, string(js)))
	}
	// A map list must not hold nil items.
	for _, js := range []string{`{"List":null}`, `{"List":[]}`, `{"List":[null]}`, `{"List":[{"Key":{},"Value":{}},null]}`, `{}`,
		`{"List":[{"Key":{"N":"AQAAAAAAAAA="},"Value":{"V":{"@type":"/gno.StringValue","value":"x"}}}]}`} {
		ds = append(ds, decodeJSON("/gno.MapList", &gnolang.MapList{}, js))
	}
	return ds
}

// gnoAliasDecodes are transactions whose message type URL is an alias of the
// registered one: Go resolves it, and re-encodes and signs the registered URL.
func gnoAliasDecodes() []Decode {
	from := crypto.AddressFromPreimage([]byte("from"))
	to := crypto.AddressFromPreimage([]byte("to"))
	rest := std.Tx{Fee: std.NewFee(2_000_000, std.NewCoin("ugnot", 1_000_000)), Memo: "alias"}
	restBz := amino.MustMarshal(rest)
	msgs := []struct {
		fullname string
		msg      std.Msg
	}{
		{"bank.MsgSend", bank.MsgSend{FromAddress: from, ToAddress: to, Amount: std.NewCoins(std.NewCoin("ugnot", 5))}},
		{"vm.m_call", vm.MsgCall{Caller: from, PkgPath: "gno.land/r/demo/counter", Func: "Incr", Args: []string{"1"}}},
	}
	var ds []Decode
	for _, m := range msgs {
		tx := rest
		tx.Msgs = []std.Msg{m.msg}
		txJSON := string(amino.MustMarshalJSON(tx))
		for _, url := range typeURLAliases(m.fullname) {
			bz := append(lenPrefixed(1, anyBytes(url, amino.MustMarshal(m.msg))), restBz...)
			ds = append(ds, decodeBin("/std.Tx", &std.Tx{}, bz))
			quoted, _ := json.Marshal(url)
			ds = append(ds, decodeJSON("/std.Tx", &std.Tx{}, strings.Replace(txJSON, `"/`+m.fullname+`"`, string(quoted), 1)))
		}
	}
	return ds
}
