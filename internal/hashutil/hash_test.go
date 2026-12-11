package hashutil

import "testing"

func TestHash(t *testing.T) {
	const want = "e6b1b0f6bfd1318bb4825bd1723d88de124d15abad8c3731fb956684f2f063b6"
	if got := Hash([]byte("body"), "secret"); got != want {
		t.Fatalf("Hash() = %s, want %s", got, want)
	}
	if Hash([]byte("body"), "secret") == Hash([]byte("body"), "other") {
		t.Fatal("different keys must produce different hashes")
	}
}
