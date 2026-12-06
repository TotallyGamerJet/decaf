// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding"
	"hash"

	"github.com/TotallyGamerJet/decaf"
)

// digests are the hashes of GoHashProvider, by Java algorithm name.
var digests = map[string]func() hash.Hash{
	"MD5":     md5.New,
	"SHA-1":   sha1.New,
	"SHA-224": sha256.New224,
	"SHA-256": sha256.New,
	"SHA-384": sha512.New384,
	"SHA-512": sha512.New,
}

// goDigest is the Go state of a GoDigest object.
type goDigest struct {
	alg string
	h   hash.Hash
}

// registerDigests installs the natives of GoDigest, which keeps a hash
// with each object.
func (l *library) registerDigests(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const gd = "org/apache/harmony/security/provider/gohash/GoDigest"
	state := func(t *decaf.Thread, o *decaf.Object) (*goDigest, error) {
		d, ok := o.Native().(*goDigest)
		if !ok {
			return nil, t.Throw("java/lang/IllegalStateException", "digest not initialized")
		}
		return d, nil
	}
	reg(gd, "init", "(Ljava/lang/String;)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[1].IsNull() {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		alg := l.vm.GoString(a[1].Ref())
		mk := digests[alg]
		if mk == nil {
			return decaf.Value{}, t.Throw("java/security/ProviderException", "no Go hash for "+alg)
		}
		h := mk()
		a[0].Ref().SetNative(&goDigest{alg, h})
		return decaf.Int(int32(h.Size())), nil
	})
	reg(gd, "update", "([BII)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := state(t, a[0].Ref())
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		d.h.Write(goBytes(b))
		return decaf.Value{}, nil
	})
	reg(gd, "finish", "([BI)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := state(t, a[0].Ref())
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), int32(d.h.Size()))
		if err != nil {
			return decaf.Value{}, err
		}
		putBytes(b, d.h.Sum(nil))
		d.h.Reset()
		return decaf.Value{}, nil
	})
	reg(gd, "reset", "()V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := state(t, a[0].Ref())
		if err != nil {
			return decaf.Value{}, err
		}
		d.h.Reset()
		return decaf.Value{}, nil
	})
	reg(gd, "copy", "(Lorg/apache/harmony/security/provider/gohash/GoDigest;)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[1].IsNull() {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		from, err := state(t, a[1].Ref())
		if err != nil {
			return decaf.Value{}, err
		}
		// Every hash of the standard library can save and restore its state.
		saved, err := from.h.(encoding.BinaryMarshaler).MarshalBinary()
		if err != nil {
			return decaf.Value{}, t.Throw("java/lang/CloneNotSupportedException", err.Error())
		}
		h := digests[from.alg]()
		if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(saved); err != nil {
			return decaf.Value{}, t.Throw("java/lang/CloneNotSupportedException", err.Error())
		}
		a[0].Ref().SetNative(&goDigest{from.alg, h})
		return decaf.Value{}, nil
	})
}
