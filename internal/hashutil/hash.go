package hashutil

import (
	"crypto/sha256"
	"encoding/hex"
)

// Hash returns SHA256(body || key) as lowercase hexadecimal.
func Hash(body []byte, key string) string {
	sum := sha256.Sum256(append(append([]byte(nil), body...), []byte(key)...))
	return hex.EncodeToString(sum[:])
}
