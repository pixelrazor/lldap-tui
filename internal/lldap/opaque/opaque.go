// Package opaque implements the client side of facebook/opaque-ke v0.7.0
// configured with LLDAP's DefaultSuite (Ristretto255, TripleDH, SHA-512, and
// Argon2id slow hashing with the fixed salt "lldap_opaque_salt").
package opaque

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"

	"github.com/gtank/ristretto255"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/hkdf"
)

const (
	// Wire sizes for opaque-ke v0.7.0 with Ristretto255 + TripleDH + SHA-512.
	elemLen        = 32
	scalarLen      = 32
	keyLen         = 32
	nonceLen       = 32
	hashLen        = sha512.Size // 64
	envelopeLen    = nonceLen + hashLen
	maskedRespLen  = keyLen + envelopeLen
	ke2MessageLen  = nonceLen + keyLen + hashLen
	credRespMinLen = elemLen + nonceLen + maskedRespLen + ke2MessageLen

	// VOPRF-06 suite constants (Ristretto255-SHA512, base mode).
	voprfModeBase = 0x00
	voprfSuiteID  = 0x0001

	// Argon2id parameters matching LLDAP's crates/auth/src/opaque.rs.
	argonSalt    = "lldap_opaque_salt"
	argonTime    = 1
	argonMemory  = 50 * 1024 // 50 MB in KiB
	argonThreads = 1
	argonKeyLen  = 128
)

var (
	strVOPRFHashToGroup   = []byte("VOPRF06-HashToGroup-")
	strVOPRFFinalize      = []byte("VOPRF06-Finalize-")
	strMaskingKey         = []byte("MaskingKey")
	strCredentialRespPad  = []byte("CredentialResponsePad")
	strAuthKey            = []byte("AuthKey")
	strExportKey          = []byte("ExportKey")
	strPrivateKey         = []byte("PrivateKey")
	strOpaqueHashToScalar = []byte("OPAQUE-HashToScalar")
	strRFC                = []byte("RFCXXXX")
	strOpaqueLabelPrefix  = []byte("OPAQUE-")
	strHandshakeSecret    = []byte("HandshakeSecret")
	strSessionKey         = []byte("SessionKey")
	strServerMAC          = []byte("ServerMAC")
	strClientMAC          = []byte("ClientMAC")
	errInvalidLogin       = errors.New("opaque: invalid credentials or server authentication failed")
	errSerialization      = errors.New("opaque: malformed message")
	errIdentityElement    = errors.New("opaque: identity group element rejected")
)

// RegistrationState holds client state between [StartRegistration] and [FinishRegistration].
type RegistrationState struct {
	password []byte
	blind    *ristretto255.Scalar
}

// Zeroize overwrites sensitive password bytes held in s.
func (s *RegistrationState) Zeroize() {
	clear(s.password)
	if s.blind != nil {
		s.blind.Zero()
	}
}

// LoginState holds client state between [StartLogin] and [FinishLogin].
type LoginState struct {
	password          []byte
	blind             *ristretto255.Scalar
	clientEphemeralSK *ristretto255.Scalar
	clientNonce       [nonceLen]byte
	serializedReq     []byte
}

// Zeroize overwrites sensitive password and ephemeral key material held in s.
func (s *LoginState) Zeroize() {
	clear(s.password)
	clear(s.serializedReq)
	if s.blind != nil {
		s.blind.Zero()
	}
	if s.clientEphemeralSK != nil {
		s.clientEphemeralSK.Zero()
	}
}

// LoginFinishResult holds the final message to send to /auth/opaque/login/finish
// along with the derived session key and export key.
type LoginFinishResult struct {
	Message    []byte
	SessionKey []byte
	ExportKey  []byte
	ServerPK   []byte
}

// StartRegistration begins an OPAQUE registration handshake for password.
// It returns the serialized 32-byte RegistrationRequest and the client state
// required for [FinishRegistration].
func StartRegistration(password []byte, rng io.Reader) ([]byte, *RegistrationState, error) {
	if rng == nil {
		rng = rand.Reader
	}
	blind, alpha, err := oprfBlind(password, rng)
	if err != nil {
		return nil, nil, err
	}
	pwCopy := make([]byte, len(password))
	copy(pwCopy, password)
	return alpha.Bytes(), &RegistrationState{
		password: pwCopy,
		blind:    blind,
	}, nil
}

// FinishRegistration completes an OPAQUE registration handshake using the
// server's serialized RegistrationResponse (beta || server_s_pk).
// It returns the serialized 192-byte RegistrationUpload message.
func FinishRegistration(state *RegistrationState, registrationResponse []byte, rng io.Reader) ([]byte, error) {
	if state == nil {
		return nil, errors.New("opaque: nil registration state")
	}
	defer state.Zeroize()
	if rng == nil {
		rng = rand.Reader
	}
	if len(registrationResponse) != elemLen+keyLen {
		return nil, fmt.Errorf("%w: registration response length %d, want %d", errSerialization, len(registrationResponse), elemLen+keyLen)
	}

	beta, err := decodeNonIdentityElement(registrationResponse[:elemLen])
	if err != nil {
		return nil, err
	}
	serverPK := registrationResponse[elemLen : elemLen+keyLen]
	if _, err := ristretto255.NewIdentityElement().SetCanonicalBytes(serverPK); err != nil {
		return nil, fmt.Errorf("%w: invalid server public key: %w", errSerialization, err)
	}

	randomizedPwd := passwordDerivedKey(state.password, state.blind, beta)
	defer clear(randomizedPwd)

	maskingKey, err := hkdfExpand(nil, randomizedPwd, strMaskingKey, hashLen)
	if err != nil {
		return nil, err
	}

	var envNonce [nonceLen]byte
	if _, err := io.ReadFull(rng, envNonce[:]); err != nil {
		return nil, fmt.Errorf("opaque: generate envelope nonce: %w", err)
	}

	clientSK, clientPK, err := deriveStaticKeypair(randomizedPwd, envNonce[:])
	if err != nil {
		return nil, err
	}
	clientSK.Zero()

	idU := lengthPrefix(clientPK, 2)
	idS := lengthPrefix(serverPK, 2)
	aad := concat(serverPK, idS, idU)

	envHMAC, _, err := sealEnvelopeRaw(randomizedPwd, envNonce[:], aad)
	if err != nil {
		return nil, err
	}

	// RegistrationUpload wire format: client_s_pk (32) || masking_key (64) || nonce (32) || hmac (64).
	upload := concat(clientPK, maskingKey, envNonce[:], envHMAC)
	return upload, nil
}

// StartLogin begins an OPAQUE login handshake for password.
// It returns the serialized 96-byte CredentialRequest and the client state
// required for [FinishLogin].
func StartLogin(password []byte, rng io.Reader) ([]byte, *LoginState, error) {
	if rng == nil {
		rng = rand.Reader
	}
	blind, alpha, err := oprfBlind(password, rng)
	if err != nil {
		return nil, nil, err
	}
	ephSK, err := randomNonZeroScalar(rng)
	if err != nil {
		return nil, nil, err
	}
	ephPK := ristretto255.NewIdentityElement().ScalarBaseMult(ephSK).Bytes()

	var clientNonce [nonceLen]byte
	if _, err := io.ReadFull(rng, clientNonce[:]); err != nil {
		return nil, nil, fmt.Errorf("opaque: generate client nonce: %w", err)
	}

	req := concat(alpha.Bytes(), clientNonce[:], ephPK)
	pwCopy := make([]byte, len(password))
	copy(pwCopy, password)
	reqCopy := make([]byte, len(req))
	copy(reqCopy, req)

	return req, &LoginState{
		password:          pwCopy,
		blind:             blind,
		clientEphemeralSK: ephSK,
		clientNonce:       clientNonce,
		serializedReq:     reqCopy,
	}, nil
}

// FinishLogin verifies the server's serialized CredentialResponse and returns
// the serialized 64-byte CredentialFinalization along with derived keys.
func FinishLogin(state *LoginState, credentialResponse []byte) (LoginFinishResult, error) {
	if state == nil {
		return LoginFinishResult{}, errors.New("opaque: nil login state")
	}
	defer state.Zeroize()

	if len(credentialResponse) < credRespMinLen {
		return LoginFinishResult{}, fmt.Errorf("%w: credential response length %d < %d", errSerialization, len(credentialResponse), credRespMinLen)
	}

	beta, err := decodeNonIdentityElement(credentialResponse[:elemLen])
	if err != nil {
		return LoginFinishResult{}, err
	}
	maskingNonce := credentialResponse[elemLen : elemLen+nonceLen]
	maskedResp := credentialResponse[elemLen+nonceLen : elemLen+nonceLen+maskedRespLen]
	ke2 := credentialResponse[elemLen+nonceLen+maskedRespLen:]
	if len(ke2) != ke2MessageLen {
		return LoginFinishResult{}, fmt.Errorf("%w: ke2 length %d, want %d", errSerialization, len(ke2), ke2MessageLen)
	}
	serverNonce := ke2[:nonceLen]
	serverEPKBytes := ke2[nonceLen : nonceLen+keyLen]
	serverMAC := ke2[nonceLen+keyLen:]

	serverEPK, err := ristretto255.NewIdentityElement().SetCanonicalBytes(serverEPKBytes)
	if err != nil {
		return LoginFinishResult{}, fmt.Errorf("%w: invalid server ephemeral key: %w", errSerialization, err)
	}

	randomizedPwd := passwordDerivedKey(state.password, state.blind, beta)
	defer clear(randomizedPwd)

	maskingKey, err := hkdfExpand(nil, randomizedPwd, strMaskingKey, hashLen)
	if err != nil {
		return LoginFinishResult{}, err
	}

	// Unmask server_s_pk (32) || envelope (nonce 32 || hmac 64).
	xorPad, err := hkdfExpandFromPRK(maskingKey, concat(maskingNonce, strCredentialRespPad), maskedRespLen)
	if err != nil {
		return LoginFinishResult{}, err
	}
	plaintext := make([]byte, maskedRespLen)
	for i := range plaintext {
		plaintext[i] = xorPad[i] ^ maskedResp[i]
	}

	serverSPKBytes := plaintext[:keyLen]
	envNonce := plaintext[keyLen : keyLen+nonceLen]
	envHMAC := plaintext[keyLen+nonceLen:]

	serverSPK, err := ristretto255.NewIdentityElement().SetCanonicalBytes(serverSPKBytes)
	if err != nil {
		return LoginFinishResult{}, errInvalidLogin
	}

	clientSSK, clientSPKBytes, err := deriveStaticKeypair(randomizedPwd, envNonce)
	if err != nil {
		return LoginFinishResult{}, err
	}
	defer clientSSK.Zero()

	idU := lengthPrefix(clientSPKBytes, 2)
	idS := lengthPrefix(serverSPKBytes, 2)
	aad := concat(serverSPKBytes, idS, idU)

	expectedEnvHMAC, exportKey, err := sealEnvelopeRaw(randomizedPwd, envNonce, aad)
	if err != nil {
		return LoginFinishResult{}, err
	}
	if !hmac.Equal(expectedEnvHMAC, envHMAC) {
		return LoginFinishResult{}, errInvalidLogin
	}

	// TripleDH key exchange (empty context matching LLDAP).
	l2Component := credentialResponse[:elemLen+nonceLen+maskedRespLen]
	ke2WithoutMAC := ke2[:nonceLen+keyLen]

	th := sha512.New()
	th.Write(strRFC)
	th.Write(lengthPrefix(nil, 2)) // empty context
	th.Write(idU)
	th.Write(state.serializedReq)
	th.Write(idS)
	th.Write(l2Component)
	th.Write(ke2WithoutMAC)
	preambleHash := th.Sum(nil)

	dh1 := ristretto255.NewIdentityElement().ScalarMult(state.clientEphemeralSK, serverEPK).Bytes()
	dh2 := ristretto255.NewIdentityElement().ScalarMult(state.clientEphemeralSK, serverSPK).Bytes()
	dh3 := ristretto255.NewIdentityElement().ScalarMult(clientSSK, serverEPK).Bytes()
	ikm := concat(dh1, dh2, dh3)
	prk := hkdf.Extract(sha512.New, ikm, nil)

	handshakeSecret, err := hkdfExpandLabelFromPRK(prk, strHandshakeSecret, preambleHash)
	if err != nil {
		return LoginFinishResult{}, err
	}
	sessionKey, err := hkdfExpandLabelFromPRK(prk, strSessionKey, preambleHash)
	if err != nil {
		return LoginFinishResult{}, err
	}
	km2, err := hkdfExpandLabelFromPRK(hkdfPRKPassthrough(handshakeSecret), strServerMAC, nil)
	if err != nil {
		return LoginFinishResult{}, err
	}
	km3, err := hkdfExpandLabelFromPRK(hkdfPRKPassthrough(handshakeSecret), strClientMAC, nil)
	if err != nil {
		return LoginFinishResult{}, err
	}

	expectedServerMAC := computeHMAC(km2, preambleHash)
	if !hmac.Equal(expectedServerMAC, serverMAC) {
		return LoginFinishResult{}, errInvalidLogin
	}

	th.Write(serverMAC)
	_ = serverNonce // included in ke2WithoutMAC
	clientMAC := computeHMAC(km3, th.Sum(nil))

	return LoginFinishResult{
		Message:    clientMAC,
		SessionKey: sessionKey,
		ExportKey:  exportKey,
		ServerPK:   append([]byte(nil), serverSPKBytes...),
	}, nil
}

func voprfContextString(mode byte) []byte {
	return []byte{mode, byte(voprfSuiteID >> 8), byte(voprfSuiteID)}
}

func oprfBlind(input []byte, rng io.Reader) (*ristretto255.Scalar, *ristretto255.Element, error) {
	blind, err := randomNonZeroScalar(rng)
	if err != nil {
		return nil, nil, err
	}
	dst := concat(strVOPRFHashToGroup, voprfContextString(voprfModeBase))
	uniform, err := expandMessageXMD(sha512.New, input, dst, hashLen)
	if err != nil {
		return nil, nil, err
	}
	mapped, err := ristretto255.NewIdentityElement().SetUniformBytes(uniform)
	if err != nil {
		return nil, nil, fmt.Errorf("opaque: map to curve: %w", err)
	}
	blinded := ristretto255.NewIdentityElement().ScalarMult(blind, mapped)
	return blind, blinded, nil
}

func passwordDerivedKey(password []byte, blind *ristretto255.Scalar, beta *ristretto255.Element) []byte {
	invBlind := ristretto255.NewScalar().Invert(blind)
	unblinded := ristretto255.NewIdentityElement().ScalarMult(invBlind, beta)
	finalizeDST := concat(strVOPRFFinalize, voprfContextString(voprfModeBase))
	hashInput := concat(
		lengthPrefix(password, 2),
		lengthPrefix(unblinded.Bytes(), 2),
		lengthPrefix(finalizeDST, 2),
	)
	oprfOutput := sha512.Sum512(hashInput)
	return argon2.IDKey(oprfOutput[:], []byte(argonSalt), argonTime, argonMemory, argonThreads, argonKeyLen)
}

func deriveStaticKeypair(randomPwd, nonce []byte) (*ristretto255.Scalar, []byte, error) {
	seed, err := hkdfExpand(nil, randomPwd, concat(nonce, strPrivateKey), keyLen)
	if err != nil {
		return nil, nil, err
	}
	uniform, err := expandMessageXMD(sha512.New, seed, strOpaqueHashToScalar, 64)
	if err != nil {
		return nil, nil, err
	}
	sk, err := ristretto255.NewScalar().SetUniformBytes(uniform)
	if err != nil {
		return nil, nil, fmt.Errorf("opaque: hash to scalar: %w", err)
	}
	pk := ristretto255.NewIdentityElement().ScalarBaseMult(sk).Bytes()
	return sk, pk, nil
}

func sealEnvelopeRaw(key, nonce, aad []byte) ([]byte, []byte, error) {
	prk := hkdf.Extract(sha512.New, key, nil)
	hmacKey, err := hkdfExpandFromPRK(prk, concat(nonce, strAuthKey), hashLen)
	if err != nil {
		return nil, nil, err
	}
	exportKey, err := hkdfExpandFromPRK(prk, concat(nonce, strExportKey), hashLen)
	if err != nil {
		return nil, nil, err
	}
	mac := hmac.New(sha512.New, hmacKey)
	mac.Write(nonce)
	mac.Write(aad)
	return mac.Sum(nil), exportKey, nil
}

func decodeNonIdentityElement(raw []byte) (*ristretto255.Element, error) {
	if len(raw) != elemLen {
		return nil, errSerialization
	}
	elem, err := ristretto255.NewIdentityElement().SetCanonicalBytes(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSerialization, err)
	}
	if elem.Equal(ristretto255.NewIdentityElement()) == 1 {
		return nil, errIdentityElement
	}
	return elem, nil
}

func randomNonZeroScalar(rng io.Reader) (*ristretto255.Scalar, error) {
	zero := ristretto255.NewScalar()
	var buf [64]byte
	for {
		if _, err := io.ReadFull(rng, buf[:]); err != nil {
			return nil, fmt.Errorf("opaque: read random scalar: %w", err)
		}
		s, err := ristretto255.NewScalar().SetUniformBytes(buf[:])
		if err != nil {
			return nil, fmt.Errorf("opaque: scalar from uniform bytes: %w", err)
		}
		if s.Equal(zero) == 0 {
			clear(buf[:])
			return s, nil
		}
	}
}

// expandMessageXMD implements expand_message_xmd from
// draft-irtf-cfrg-hash-to-curve-10 (matching opaque-ke v0.7.0).
func expandMessageXMD(newHash func() hash.Hash, msg, dst []byte, lenInBytes int) ([]byte, error) {
	h := newHash()
	bInBytes := h.Size()
	rInBytes := h.BlockSize()

	ell := (lenInBytes + bInBytes - 1) / bInBytes
	if ell > 255 || len(dst) > 255 || lenInBytes > 65535 {
		return nil, errors.New("opaque: expand_message_xmd parameter out of bounds")
	}

	dstPrime := append(append([]byte(nil), dst...), byte(len(dst)))
	zPad := make([]byte, rInBytes)
	libStr := []byte{byte(lenInBytes >> 8), byte(lenInBytes)}

	h.Reset()
	h.Write(zPad)
	h.Write(msg)
	h.Write(libStr)
	h.Write([]byte{0})
	h.Write(dstPrime)
	b0 := h.Sum(nil)

	h.Reset()
	h.Write(b0)
	h.Write([]byte{1})
	h.Write(dstPrime)
	bi := h.Sum(nil)

	uniform := make([]byte, 0, ell*bInBytes)
	uniform = append(uniform, bi...)

	xored := make([]byte, bInBytes)
	for i := 2; i <= ell; i++ {
		for j := range bInBytes {
			xored[j] = b0[j] ^ bi[j]
		}
		h.Reset()
		h.Write(xored)
		h.Write([]byte{byte(i)})
		h.Write(dstPrime)
		bi = h.Sum(nil)
		uniform = append(uniform, bi...)
	}

	return uniform[:lenInBytes], nil
}

func hkdfExpand(salt, ikm, info []byte, length int) ([]byte, error) {
	prk := hkdf.Extract(sha512.New, ikm, salt)
	return hkdfExpandFromPRK(prk, info, length)
}

func hkdfExpandFromPRK(prk, info []byte, length int) ([]byte, error) {
	r := hkdf.Expand(sha512.New, prk, info)
	out := make([]byte, length)
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, fmt.Errorf("opaque: hkdf expand: %w", err)
	}
	return out, nil
}

func hkdfPRKPassthrough(prk []byte) []byte {
	return prk
}

func hkdfExpandLabelFromPRK(prk, label, context []byte) ([]byte, error) {
	if len(label)+len(strOpaqueLabelPrefix) > 255 || len(context) > 255 {
		return nil, errors.New("opaque: hkdf label out of bounds")
	}
	opaqueLabel := concat(strOpaqueLabelPrefix, label)
	hkdfLabel := make([]byte, 0, 2+1+len(opaqueLabel)+1+len(context))
	hkdfLabel = append(hkdfLabel, byte(hashLen>>8), byte(hashLen))
	hkdfLabel = append(hkdfLabel, lengthPrefix(opaqueLabel, 1)...)
	hkdfLabel = append(hkdfLabel, lengthPrefix(context, 1)...)
	return hkdfExpandFromPRK(prk, hkdfLabel, hashLen)
}

func computeHMAC(key, data []byte) []byte {
	m := hmac.New(sha512.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func lengthPrefix(b []byte, sizeBytes int) []byte {
	out := make([]byte, sizeBytes+len(b))
	switch sizeBytes {
	case 1:
		out[0] = byte(len(b))
	case 2:
		binary.BigEndian.PutUint16(out[:2], uint16(len(b)))
	default:
		panic("unsupported sizeBytes")
	}
	copy(out[sizeBytes:], b)
	return out
}

func concat(slices ...[]byte) []byte {
	total := 0
	for _, s := range slices {
		total += len(s)
	}
	out := make([]byte, 0, total)
	for _, s := range slices {
		out = append(out, s...)
	}
	return out
}
