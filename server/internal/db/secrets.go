package db

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

const secretPrefix = "enc:v1:"

// SetSecretKey derives the AES-256 key used to protect secrets stored in app_settings.
// Callers should pass a dedicated UNIWORKER_SECRET_KEY, or fall back to a strong JWT secret.
func (s *Store) SetSecretKey(material string) {
	if material == "" {
		s.secretKey = nil
		return
	}
	sum := sha256.Sum256([]byte("uniworker/app-settings/v1|" + material))
	s.secretKey = sum[:]
}

// SecretsEnabled reports whether at-rest encryption is configured.
func (s *Store) SecretsEnabled() bool { return len(s.secretKey) == 32 }

func (s *Store) encryptSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if !s.SecretsEnabled() {
		return "", errors.New("未配置加密密钥，拒绝以明文保存密钥")
	}
	block, err := aes.NewCipher(s.secretKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return secretPrefix + base64.StdEncoding.EncodeToString(ct), nil
}

func (s *Store) decryptSecret(stored string) (string, error) {
	if !strings.HasPrefix(stored, secretPrefix) {
		return stored, nil // legacy plaintext; migrated by MigrateSecrets
	}
	if !s.SecretsEnabled() {
		return "", errors.New("缺少加密密钥，无法解密")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.secretKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文损坏")
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("解密失败：加密密钥与保存时不一致")
	}
	return string(pt), nil
}

// GetSecretSetting returns the decrypted value, or "" when unset or undecryptable.
func (s *Store) GetSecretSetting(ctx context.Context, key string) string {
	v, err := s.decryptSecret(s.GetSetting(ctx, key))
	if err != nil {
		return ""
	}
	return v
}

// SetSecretSetting encrypts plain with AES-256-GCM and stores it in app_settings.
func (s *Store) SetSecretSetting(ctx context.Context, key, plain string) error {
	enc, err := s.encryptSecret(plain)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, key, enc)
}

// MigrateSecrets encrypts any legacy plaintext secret still stored in app_settings.
func (s *Store) MigrateSecrets(ctx context.Context) (int, error) {
	if !s.SecretsEnabled() {
		return 0, nil
	}
	n := 0
	for _, k := range []string{"llm_api_key"} {
		v := s.GetSetting(ctx, k)
		if v == "" || strings.HasPrefix(v, secretPrefix) {
			continue
		}
		enc, err := s.encryptSecret(v)
		if err != nil {
			return n, err
		}
		if err := s.SetSetting(ctx, k, enc); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
