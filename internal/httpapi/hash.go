package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
)

func hashForHTTP(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
