package daemonws

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/hkdf"
)

const (
	hkdfInfoC2S = "uniworker-e2ee-v1-c2s"
	hkdfInfoS2C = "uniworker-e2ee-v1-s2c"
	maxSkewSec  = 120
)

// EncFrame is an AES-256-GCM encrypted payload envelope with strictly monotonic seq & timestamp replay protection.
type EncFrame struct {
	Seq        uint64 `json:"seq"`
	Ts         int64  `json:"ts"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ct"`
}

// IdentityKeyPair holds an agent's persistent Ed25519 device identity.
type IdentityKeyPair struct {
	PublicKey  string `json:"publicKey"`  // base64 raw 32-byte Ed25519 pubkey
	PrivateKey string `json:"privateKey"` // base64 raw 64-byte Ed25519 privkey
}

func GenerateIdentityKey() (IdentityKeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return IdentityKeyPair{}, err
	}
	return IdentityKeyPair{
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
		PrivateKey: base64.StdEncoding.EncodeToString(priv),
	}, nil
}

func SignChallenge(privB64 string, msg []byte) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(privB64)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return "", errors.New("invalid ed25519 private key")
	}
	sig := ed25519.Sign(ed25519.PrivateKey(raw), msg)
	return base64.StdEncoding.EncodeToString(sig), nil
}

func VerifyChallenge(pubB64 string, msg []byte, sigB64 string) bool {
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), msg, sig)
}

func KeyFingerprint(pubB64 string) string {
	raw, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(raw) == 0 {
		sum := sha256.Sum256([]byte(pubB64))
		return "sha256:" + hex.EncodeToString(sum[:8])
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:8])
}

func HashEnrollToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func RandomNonceB64(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

func ChallengeTranscript(nonce, runnerID, agentX25519Pub, serverX25519Pub string) []byte {
	return []byte(fmt.Sprintf("uniworker-zt-v1|%s|%s|%s|%s", nonce, runnerID, agentX25519Pub, serverX25519Pub))
}

func ServerChallengeTranscript(nonce, serverX25519Pub string, serverTime int64) []byte {
	return []byte(fmt.Sprintf("uniworker-srv-v1|%s|%s|%d", nonce, serverX25519Pub, serverTime))
}

func GenerateEphemeralX25519() (*ecdh.PrivateKey, string, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	return priv, base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

// E2EESession provides authenticated forward-secret AES-256-GCM encryption on top of WSS.
// Client->Server and Server->Client use distinct HKDF-derived keys with strict seq replay rejection.
type E2EESession struct {
	sendAEAD cipher.AEAD
	recvAEAD cipher.AEAD

	sendMu  sync.Mutex
	sendSeq uint64

	recvMu  sync.Mutex
	lastSeq uint64
}

func NewE2EESession(localPriv *ecdh.PrivateKey, peerPubB64, saltB64 string, isServer bool) (*E2EESession, error) {
	peerRaw, err := base64.StdEncoding.DecodeString(peerPubB64)
	if err != nil {
		return nil, fmt.Errorf("decode peer x25519 pub: %w", err)
	}
	peerPub, err := ecdh.X25519().NewPublicKey(peerRaw)
	if err != nil {
		return nil, fmt.Errorf("parse peer x25519 pub: %w", err)
	}
	shared, err := localPriv.ECDH(peerPub)
	if err != nil {
		return nil, fmt.Errorf("x25519 ecdh: %w", err)
	}
	salt, _ := base64.StdEncoding.DecodeString(saltB64)

	c2sKey, err := deriveKey(shared, salt, hkdfInfoC2S)
	if err != nil {
		return nil, err
	}
	s2cKey, err := deriveKey(shared, salt, hkdfInfoS2C)
	if err != nil {
		return nil, err
	}

	var sendKey, recvKey []byte
	if isServer {
		sendKey, recvKey = s2cKey, c2sKey
	} else {
		sendKey, recvKey = c2sKey, s2cKey
	}
	sendAEAD, err := newGCM(sendKey)
	if err != nil {
		return nil, err
	}
	recvAEAD, err := newGCM(recvKey)
	if err != nil {
		return nil, err
	}
	return &E2EESession{sendAEAD: sendAEAD, recvAEAD: recvAEAD}, nil
}

func deriveKey(secret, salt []byte, info string) ([]byte, error) {
	r := hkdf.New(sha256.New, secret, salt, []byte(info))
	k := make([]byte, 32)
	if _, err := io.ReadFull(r, k); err != nil {
		return nil, err
	}
	return k, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

func (s *E2EESession) Encrypt(plaintext []byte) (EncFrame, error) {
	s.sendMu.Lock()
	s.sendSeq++
	seq := s.sendSeq
	s.sendMu.Unlock()

	ts := time.Now().Unix()
	nonce := make([]byte, s.sendAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return EncFrame{}, err
	}
	aad := []byte(fmt.Sprintf("%d:%d", seq, ts))
	ct := s.sendAEAD.Seal(nil, nonce, plaintext, aad)
	return EncFrame{
		Seq:        seq,
		Ts:         ts,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}, nil
}

func (s *E2EESession) Decrypt(frame EncFrame) ([]byte, error) {
	now := time.Now().Unix()
	if frame.Ts < now-maxSkewSec || frame.Ts > now+maxSkewSec {
		return nil, errors.New("e2ee frame expired or clock skew exceeded")
	}
	s.recvMu.Lock()
	if frame.Seq == 0 || frame.Seq <= s.lastSeq {
		s.recvMu.Unlock()
		return nil, fmt.Errorf("e2ee replay rejected: seq=%d last=%d", frame.Seq, s.lastSeq)
	}
	s.recvMu.Unlock()

	nonce, err := base64.StdEncoding.DecodeString(frame.Nonce)
	if err != nil || len(nonce) != s.recvAEAD.NonceSize() {
		return nil, errors.New("invalid e2ee nonce")
	}
	ct, err := base64.StdEncoding.DecodeString(frame.Ciphertext)
	if err != nil {
		return nil, errors.New("invalid e2ee ciphertext")
	}
	aad := []byte(fmt.Sprintf("%d:%d", frame.Seq, frame.Ts))
	pt, err := s.recvAEAD.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, fmt.Errorf("e2ee decrypt failed: %w", err)
	}
	s.recvMu.Lock()
	if frame.Seq > s.lastSeq {
		s.lastSeq = frame.Seq
	}
	s.recvMu.Unlock()
	return pt, nil
}
