package opaque

import (
	"bytes"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"slices"
	"testing"

	"github.com/gtank/ristretto255"
)

func TestExpandMessageXMDVectors(t *testing.T) {
	// Test vectors from draft-irtf-cfrg-hash-to-curve-10 Section K.1 (matching opaque-ke v0.7.0).
	dst := []byte("QUUX-V01-CS02-with-expander")
	vectors := []struct {
		msg  string
		size int
		want string
	}{
		{"", 0x20, "f659819a6473c1835b25ea59e3d38914c98b374f0970b7e4c92181df928fca88"},
		{"abc", 0x20, "1c38f7c211ef233367b2420d04798fa4698080a8901021a795a1151775fe4da7"},
		{"abcdef0123456789", 0x20, "8f7e7b66791f0da0dbb5ec7c22ec637f79758c0a48170bfb7c4611bd304ece89"},
		{"", 0x80, "8bcffd1a3cae24cf9cd7ab85628fd111bb17e3739d3b53f89580d217aa79526f1708354a76a402d3569d6a9d19ef3de4d0b991e4f54b9f20dcde9b95a66824cbdf6c1a963a1913d43fd7ac443a02fc5d9d8d77e2071b86ab114a9f34150954a7531da568a1ea8c760861c0cde2005afc2c114042ee7b5848f5303f0611cf297f"},
	}

	for _, tv := range vectors {
		got, err := expandMessageXMD(sha256.New, []byte(tv.msg), dst, tv.size)
		if err != nil {
			t.Fatalf("expandMessageXMD(%q) error: %v", tv.msg, err)
		}
		if hex.EncodeToString(got) != tv.want {
			t.Fatalf("expandMessageXMD(%q, %d) = %x, want %s", tv.msg, tv.size, got, tv.want)
		}
	}
}

func TestRegistrationAndLoginRoundTrip(t *testing.T) {
	// Minimal in-test server implementing opaque-ke v0.7.0 server side.
	oprfSeed := make([]byte, hashLen)
	if _, err := io.ReadFull(rand.Reader, oprfSeed); err != nil {
		t.Fatal(err)
	}
	serverSK, err := randomNonZeroScalar(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverPK := ristretto255.NewIdentityElement().ScalarBaseMult(serverSK).Bytes()
	credID := []byte("alice")

	oprfKeyBytes, err := hkdfExpandFromPRK(oprfSeed, slices.Concat(credID, []byte("OprfKey")), keyLen)
	if err != nil {
		t.Fatal(err)
	}
	oprfUniform, err := expandMessageXMD(sha512.New, oprfKeyBytes, nil, 64)
	if err != nil {
		t.Fatal(err)
	}
	oprfKey, err := ristretto255.NewScalar().SetUniformBytes(oprfUniform)
	if err != nil {
		t.Fatal(err)
	}

	// Registration
	regReq, regState, err := StartRegistration([]byte("correct-horse-battery-staple"), rand.Reader)
	if err != nil {
		t.Fatalf("StartRegistration: %v", err)
	}
	alpha, err := decodeNonIdentityElement(regReq)
	if err != nil {
		t.Fatal(err)
	}
	beta := ristretto255.NewIdentityElement().ScalarMult(oprfKey, alpha)
	regResp := slices.Concat(beta.Bytes(), serverPK)

	upload, err := FinishRegistration(regState, regResp, rand.Reader)
	if err != nil {
		t.Fatalf("FinishRegistration: %v", err)
	}
	if len(upload) != keyLen+hashLen+envelopeLen {
		t.Fatalf("unexpected upload length %d", len(upload))
	}
	clientSPKBytes := upload[:keyLen]
	maskingKey := upload[keyLen : keyLen+hashLen]
	envelope := upload[keyLen+hashLen:]

	clientSPK, err := ristretto255.NewIdentityElement().SetCanonicalBytes(clientSPKBytes)
	if err != nil {
		t.Fatal(err)
	}

	runLogin := func(pw string) error {
		credReq, loginState, err := StartLogin([]byte(pw), rand.Reader)
		if err != nil {
			return err
		}
		lAlpha, err := decodeNonIdentityElement(credReq[:elemLen])
		if err != nil {
			return err
		}
		clientEPK, err := ristretto255.NewIdentityElement().SetCanonicalBytes(credReq[elemLen+nonceLen:])
		if err != nil {
			return err
		}
		lBeta := ristretto255.NewIdentityElement().ScalarMult(oprfKey, lAlpha)

		maskingNonce := make([]byte, nonceLen)
		_, _ = io.ReadFull(rand.Reader, maskingNonce)
		xorPad, err := hkdfExpandFromPRK(maskingKey, slices.Concat(maskingNonce, strCredentialRespPad), maskedRespLen)
		if err != nil {
			return err
		}
		plain := slices.Concat(serverPK, envelope)
		masked := make([]byte, maskedRespLen)
		for i := range masked {
			masked[i] = xorPad[i] ^ plain[i]
		}

		serverNonce := make([]byte, nonceLen)
		_, _ = io.ReadFull(rand.Reader, serverNonce)
		serverESK, err := randomNonZeroScalar(rand.Reader)
		if err != nil {
			return err
		}
		serverEPK := ristretto255.NewIdentityElement().ScalarBaseMult(serverESK).Bytes()

		idU := lengthPrefix16(clientSPKBytes)
		idS := lengthPrefix16(serverPK)
		l2 := slices.Concat(lBeta.Bytes(), maskingNonce, masked)

		th := sha512.New()
		th.Write(strRFC)
		th.Write(lengthPrefix16(nil))
		th.Write(idU)
		th.Write(credReq)
		th.Write(idS)
		th.Write(l2)
		th.Write(serverNonce)
		th.Write(serverEPK)
		preambleHash := th.Sum(nil)

		dh1 := ristretto255.NewIdentityElement().ScalarMult(serverESK, clientEPK).Bytes()
		dh2 := ristretto255.NewIdentityElement().ScalarMult(serverSK, clientEPK).Bytes()
		dh3 := ristretto255.NewIdentityElement().ScalarMult(serverESK, clientSPK).Bytes()
		prk, err := hkdf.Extract(sha512.New, slices.Concat(dh1, dh2, dh3), nil)
		if err != nil {
			return err
		}
		hs, _ := hkdfExpandLabelFromPRK(prk, strHandshakeSecret, preambleHash)
		sk, _ := hkdfExpandLabelFromPRK(prk, strSessionKey, preambleHash)
		km2, _ := hkdfExpandLabelFromPRK(hs, strServerMAC, nil)
		km3, _ := hkdfExpandLabelFromPRK(hs, strClientMAC, nil)

		sMAC := computeHMAC(km2, preambleHash)
		th.Write(sMAC)
		expectedCMAC := computeHMAC(km3, th.Sum(nil))

		credResp := slices.Concat(l2, serverNonce, serverEPK, sMAC)
		res, err := FinishLogin(loginState, credResp)
		if err != nil {
			return err
		}
		if !bytes.Equal(res.Message, expectedCMAC) {
			t.Fatalf("client MAC mismatch")
		}
		if !bytes.Equal(res.SessionKey, sk) {
			t.Fatalf("session key mismatch")
		}
		return nil
	}

	if err := runLogin("correct-horse-battery-staple"); err != nil {
		t.Fatalf("expected valid login to succeed, got: %v", err)
	}
	if err := runLogin("wrong-password"); err == nil {
		t.Fatal("expected wrong password login to fail")
	}
}
