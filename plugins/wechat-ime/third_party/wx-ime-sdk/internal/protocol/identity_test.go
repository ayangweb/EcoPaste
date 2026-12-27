package protocol

import (
	"bytes"
	"encoding/pem"
	"strings"
	"testing"
)

// Vectors generated with OpenSSL 3.0.2:
//
//	openssl ecparam -name secp128r1 -genkey -noout
//	openssl pkcs8 -topk8 -nocrypt
//	openssl pkeyutl -derive
const (
	opensslKeyAPEM = "-----BEGIN PRIVATE KEY-----\n" +
		"MFQCAQAwEAYHKoZIzj0CAQYFK4EEABwEPTA7AgEBBBBdRRfOLBnL0F86hNiC6Sov\n" +
		"oSQDIgAEbSBoUCOFv05o0olQoaWD0zlF4wefcL0FLMT/1F4EoPY=\n" +
		"-----END PRIVATE KEY-----\n"
	opensslKeyAPublic  = "046D2068502385BF4E68D28950A1A583D33945E3079F70BD052CC4FFD45E04A0F6"
	opensslKeyBPublic  = "04AB761234DD37D69917A8C0836A847E77C730C37F35A6F3D17D80C8BEC1777FA2"
	opensslSharedKeyAB = "9CEE50C669B26628ABF8B717AB7C1F28"
)

func TestPublicKeyMatchesOpenSSL(t *testing.T) {
	got, err := PublicKey([]byte(opensslKeyAPEM))
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	if got != opensslKeyAPublic {
		t.Fatalf("PublicKey = %s, want %s", got, opensslKeyAPublic)
	}
}

func TestAgreeMatchesOpenSSL(t *testing.T) {
	got, err := Agree([]byte(opensslKeyAPEM), opensslKeyBPublic)
	if err != nil {
		t.Fatalf("Agree: %v", err)
	}
	if string(got) != opensslSharedKeyAB {
		t.Fatalf("Agree = %s, want %s", got, opensslSharedKeyAB)
	}
}

func TestGenerateIdentityRoundTrip(t *testing.T) {
	keyA, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity A: %v", err)
	}
	keyB, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity B: %v", err)
	}
	if bytes.Equal(keyA, keyB) {
		t.Fatal("GenerateIdentity returned duplicate keys")
	}
	block, _ := pem.Decode(keyA)
	if block == nil || block.Type != "PRIVATE KEY" {
		t.Fatalf("GenerateIdentity did not return a PKCS#8 PRIVATE KEY PEM")
	}

	pubA, err := PublicKey(keyA)
	if err != nil {
		t.Fatalf("PublicKey A: %v", err)
	}
	pubB, err := PublicKey(keyB)
	if err != nil {
		t.Fatalf("PublicKey B: %v", err)
	}
	if len(pubA) != 66 || !strings.HasPrefix(pubA, "04") {
		t.Fatalf("PublicKey A = %q, want uncompressed point hex", pubA)
	}

	secretAB, err := Agree(keyA, pubB)
	if err != nil {
		t.Fatalf("Agree A+B: %v", err)
	}
	secretBA, err := Agree(keyB, pubA)
	if err != nil {
		t.Fatalf("Agree B+A: %v", err)
	}
	if !bytes.Equal(secretAB, secretBA) || len(secretAB) != 32 {
		t.Fatalf("ECDH mismatch: %s vs %s", secretAB, secretBA)
	}
}

func TestInvalidIdentities(t *testing.T) {
	if _, err := PublicKey(nil); err == nil {
		t.Fatal("expected empty identity error")
	}
	if _, err := PublicKey([]byte("not a key")); err == nil {
		t.Fatal("expected invalid identity error")
	}
	tampered := strings.Replace(opensslKeyAPEM, "oSQDIgAEbSBo", "oSQDIgAEbSBA", 1)
	if tampered == opensslKeyAPEM {
		t.Fatal("test key tampering did not change PEM")
	}
	if _, err := PublicKey([]byte(tampered)); err == nil {
		t.Fatal("expected tampered public key to be rejected")
	}
	if _, err := Agree([]byte(opensslKeyAPEM), "00"); err == nil {
		t.Fatal("expected invalid peer public key error")
	}
	if _, err := Agree(nil, opensslKeyBPublic); err == nil {
		t.Fatal("expected empty identity error")
	}
}
