package bekk

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"bekk/internal/schema"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const CookieName = "jit"

var ErrNoSession = errors.New("no session")

func encrypt(plaintext []byte, key []byte) ([]byte, error) {
	// 1. Create a new AES cipher block using the secret key
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	// 2. Wrap the block in Galois Counter Mode (GCM)
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 3. Create a unique nonce (never reuse a nonce with the same key)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	// 4. Encrypt data and prepend the nonce to the result
	// The Seal method appends the encrypted data to the first argument (nonce)
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func decrypt(ciphertext []byte, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	// Extract nonce and actual encrypted data
	nonce, actualCiphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, actualCiphertext, nil)
}

func CreateSession(ctx context.Context, g *gorm.DB, value string) (http.Cookie, error) {
	session := new(schema.Session)
	session.ID = uuid.NewString()
	session.Value = value

	err := gorm.G[schema.Session](g).Create(ctx, session)
	if err != nil {
		return http.Cookie{}, err
	}

	encrypted, err := encrypt([]byte(session.ID), []byte(os.Getenv("SESSION_SECRET")))
	if err != nil {
		return http.Cookie{}, err
	}

	encoded := base64.RawURLEncoding.EncodeToString(encrypted)

	cookie := http.Cookie{
		Name:     CookieName,
		Value:    encoded,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
		MaxAge:   int((24 * 7 * time.Hour).Seconds()),
		Path:     "/",
	}

	return cookie, nil
}

func GetSession(r *http.Request, g *gorm.DB) (string, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		if errors.Is(err, http.ErrNoCookie) {
			return "", ErrNoSession
		}

		return "", err
	}

	decoded, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return "", err
	}

	decrypted, err := decrypt(decoded, []byte(os.Getenv("SESSION_SECRET")))
	if err != nil {
		return "", err
	}

	sessionID := string(decrypted)

	session, err := gorm.G[schema.Session](g).Where("id = ?", sessionID).First(r.Context())
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrNoSession
		}

		return "", err
	}

	return session.Value, nil
}
