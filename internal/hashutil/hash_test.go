package hashutil

import (
 "crypto/hmac"
 "crypto/sha256"
 "encoding/base64"
 "testing"
)

func TestHash(t *testing.T) {
 h := hmac.New(sha256.New, []byte("secret"))
 _, _ = h.Write([]byte("body"))
 want := base64.StdEncoding.EncodeToString(h.Sum(nil))
 if got := Hash([]byte("body"), "secret"); got != want {
  t.Fatalf("Hash() = %s, want %s", got, want)
 }
 if Hash([]byte("body"), "secret") == Hash([]byte("body"), "other") {
  t.Fatal("different keys must produce different hashes")
 }
}
