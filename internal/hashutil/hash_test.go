package hashutil

import "testing"

func TestHash(t *testing.T) {
	// printf body | openssl dgst -sha256 -hmac secret -binary | openssl base64
	const want = "3EaYNVf+oSe0OvchRn65s/3iM4/j4U9RlSqoR4wT01U="
	if got := Hash([]byte("body"), "secret"); got != want {
		t.Fatalf("Hash() = %s, want %s", got, want)
	}
	if Hash([]byte("body"), "secret") == Hash([]byte("body"), "other") {
		t.Fatal("different keys must produce different hashes")
	}
}
