// Package protocol implements the control wire format shared with the Rust SDK.
package protocol

import (
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
)

// secp128r1 (OID 1.3.132.0.28) is the curve used by WeChat IME pairing.
//
// The upstream SDK implements these three functions with cgo and OpenSSL.
// EcoPaste keeps a local copy of the SDK with this pure-Go implementation so
// the plugin builds and runs on Windows, Linux and macOS without a C
// toolchain or an OpenSSL installation. The key format and ECDH output stay
// byte-for-byte compatible with OpenSSL and the Rust SDK.
var (
	oidPublicKeyECDSA = asn1.ObjectIdentifier{1, 2, 840, 10045, 2, 1}
	oidSecp128r1      = asn1.ObjectIdentifier{1, 3, 132, 0, 28}

	secp128r1Curve = &elliptic.CurveParams{
		Name:    "secp128r1",
		BitSize: 128,
		P:       mustBigInt("FFFFFFFDFFFFFFFFFFFFFFFFFFFFFFFF"),
		N:       mustBigInt("FFFFFFFE0000000075A30D1B9038A115"),
		B:       mustBigInt("E87579C11079F43DD824993C2CEE5ED3"),
		Gx:      mustBigInt("161FF7528B899B2D0C28607CA52C5B86"),
		Gy:      mustBigInt("CF5AC8395BAFEB13C02DA292DDED7A83"),
	}
)

type pkcs8PrivateKey struct {
	Version    int
	Algo       pkix.AlgorithmIdentifier
	PrivateKey []byte
}

type ecPrivateKey struct {
	Version       int
	PrivateKey    []byte
	NamedCurveOID asn1.ObjectIdentifier `asn1:"optional,explicit,tag:0"`
	PublicKey     asn1.BitString        `asn1:"optional,explicit,tag:1"`
}

func mustBigInt(s string) *big.Int {
	v, ok := new(big.Int).SetString(s, 16)
	if !ok {
		panic("wxime: invalid secp128r1 parameter")
	}
	return v
}

// GenerateIdentity creates a new PKCS#8 PEM encoded secp128r1 private key,
// matching the layout produced by OpenSSL PEM_write_bio_PKCS8PrivateKey.
func GenerateIdentity() ([]byte, error) {
	limit := new(big.Int).Sub(secp128r1Curve.N, big.NewInt(1))
	d, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, err
	}
	d.Add(d, big.NewInt(1))

	x, y := secp128r1Curve.ScalarBaseMult(d.Bytes())
	if x.Sign() == 0 && y.Sign() == 0 {
		return nil, errors.New("wxime: secp128r1 identity generation failed")
	}

	private := make([]byte, 16)
	d.FillBytes(private)
	public := encodePublicPoint(x, y)

	inner, err := asn1.Marshal(ecPrivateKey{
		Version:    1,
		PrivateKey: private,
		PublicKey:  asn1.BitString{Bytes: public, BitLength: len(public) * 8},
	})
	if err != nil {
		return nil, err
	}
	curveOID, err := asn1.Marshal(oidSecp128r1)
	if err != nil {
		return nil, err
	}
	der, err := asn1.Marshal(pkcs8PrivateKey{
		Version: 0,
		Algo: pkix.AlgorithmIdentifier{
			Algorithm:  oidPublicKeyECDSA,
			Parameters: asn1.RawValue{FullBytes: curveOID},
		},
		PrivateKey: inner,
	})
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// PublicKey returns the uncompressed secp128r1 public point as uppercase hex.
func PublicKey(pemBytes []byte) (string, error) {
	if len(pemBytes) == 0 {
		return "", errors.New("wxime: empty identity")
	}
	_, x, y, err := parseIdentity(pemBytes)
	if err != nil {
		return "", errors.New("wxime: invalid secp128r1 identity")
	}
	return strings.ToUpper(hex.EncodeToString(encodePublicPoint(x, y))), nil
}

// Agree performs ECDH between the encoded private identity and the peer's
// uncompressed public point, returning the 16-byte x coordinate as uppercase
// hex to match OpenSSL ECDH_compute_key output.
func Agree(pemBytes []byte, public string) ([]byte, error) {
	peer, err := hex.DecodeString(public)
	if err != nil || len(peer) != 33 || peer[0] != 4 || len(pemBytes) == 0 {
		return nil, errors.New("wxime: invalid peer public key")
	}
	px, py, err := parsePublicPoint(peer)
	if err != nil {
		return nil, errors.New("wxime: ECDH agreement failed")
	}
	d, _, _, err := parseIdentity(pemBytes)
	if err != nil {
		return nil, errors.New("wxime: ECDH agreement failed")
	}
	sx, sy := secp128r1Curve.ScalarMult(px, py, d.Bytes())
	if sx.Sign() == 0 && sy.Sign() == 0 {
		return nil, errors.New("wxime: ECDH agreement failed")
	}
	secret := make([]byte, 16)
	sx.FillBytes(secret)
	return []byte(strings.ToUpper(hex.EncodeToString(secret))), nil
}

func parseIdentity(pemBytes []byte) (d, x, y *big.Int, err error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, nil, nil, errors.New("wxime: invalid PEM")
	}
	var innerBytes []byte
	switch block.Type {
	case "PRIVATE KEY":
		var outer pkcs8PrivateKey
		rest, err := asn1.Unmarshal(block.Bytes, &outer)
		if err != nil || len(rest) != 0 || outer.Version != 0 || !outer.Algo.Algorithm.Equal(oidPublicKeyECDSA) {
			return nil, nil, nil, errors.New("wxime: invalid PKCS#8 key")
		}
		var curveOID asn1.ObjectIdentifier
		rest, err = asn1.Unmarshal(outer.Algo.Parameters.FullBytes, &curveOID)
		if err != nil || len(rest) != 0 || !curveOID.Equal(oidSecp128r1) {
			return nil, nil, nil, errors.New("wxime: unsupported curve")
		}
		innerBytes = outer.PrivateKey
	case "EC PRIVATE KEY":
		innerBytes = block.Bytes
	default:
		return nil, nil, nil, errors.New("wxime: unsupported PEM type")
	}

	var inner ecPrivateKey
	rest, err := asn1.Unmarshal(innerBytes, &inner)
	if err != nil || len(rest) != 0 || inner.Version != 1 {
		return nil, nil, nil, errors.New("wxime: invalid EC private key")
	}
	if block.Type == "EC PRIVATE KEY" {
		// SEC1 keys carry the curve inside the key itself.
		if !inner.NamedCurveOID.Equal(oidSecp128r1) {
			return nil, nil, nil, errors.New("wxime: unsupported curve")
		}
	} else if len(inner.NamedCurveOID) != 0 && !inner.NamedCurveOID.Equal(oidSecp128r1) {
		return nil, nil, nil, errors.New("wxime: unsupported curve")
	}
	if len(inner.PrivateKey) == 0 || len(inner.PrivateKey) > 16 {
		return nil, nil, nil, errors.New("wxime: invalid private scalar")
	}
	d = new(big.Int).SetBytes(inner.PrivateKey)
	if d.Sign() <= 0 || d.Cmp(secp128r1Curve.N) >= 0 {
		return nil, nil, nil, errors.New("wxime: invalid private scalar")
	}

	x, y = secp128r1Curve.ScalarBaseMult(d.Bytes())
	if x.Sign() == 0 && y.Sign() == 0 {
		return nil, nil, nil, errors.New("wxime: invalid private scalar")
	}
	if inner.PublicKey.BitLength != 0 {
		raw := inner.PublicKey.Bytes
		if inner.PublicKey.BitLength != len(raw)*8 || len(raw) != 33 || raw[0] != 4 {
			return nil, nil, nil, errors.New("wxime: invalid public key")
		}
		pubX, pubY, err := parsePublicPoint(raw)
		if err != nil || pubX.Cmp(x) != 0 || pubY.Cmp(y) != 0 {
			return nil, nil, nil, errors.New("wxime: public key does not match private key")
		}
	}
	return d, x, y, nil
}

func parsePublicPoint(raw []byte) (*big.Int, *big.Int, error) {
	if len(raw) != 33 || raw[0] != 4 {
		return nil, nil, errors.New("wxime: invalid public point")
	}
	x := new(big.Int).SetBytes(raw[1:17])
	y := new(big.Int).SetBytes(raw[17:33])
	if (x.Sign() == 0 && y.Sign() == 0) || !secp128r1Curve.IsOnCurve(x, y) {
		return nil, nil, errors.New("wxime: invalid public point")
	}
	return x, y, nil
}

func encodePublicPoint(x, y *big.Int) []byte {
	out := make([]byte, 33)
	out[0] = 4
	x.FillBytes(out[1:17])
	y.FillBytes(out[17:33])
	return out
}
