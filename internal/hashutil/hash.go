package hashutil

import (
 "crypto/hmac"
 "crypto/sha256"
 "encoding/base64"
)

// Hash returns a base64-encoded HMAC-SHA256 of the uncompressed message.
func Hash(body []byte, key string) string {
 h := hmac.New(sha256.New, []byte(key))
 _, _ = h.Write(body)
 return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
