package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	encoded, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}

	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoding prefix: %s", encoded)
	}

	ok, err := verifyPassword("correct horse battery staple", encoded)
	if err != nil || !ok {
		t.Fatalf("verify correct password: ok=%v err=%v", ok, err)
	}

	ok, err = verifyPassword("wrong password", encoded)
	if err != nil || ok {
		t.Fatalf("verify wrong password: ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordUsesUniqueSalts(t *testing.T) {
	a, err := hashPassword("same password")
	if err != nil {
		t.Fatal(err)
	}
	b, err := hashPassword("same password")
	if err != nil {
		t.Fatal(err)
	}

	if a == b {
		t.Fatal("two hashes of the same password are identical; salt is not random")
	}
}

func TestVerifyPasswordHonoursStoredParams(t *testing.T) {
	cheap := argon2Params{memory: 1024, time: 1, threads: 1, saltLen: 8, keyLen: 16}
	encoded, err := hashPasswordWith("old-params-password", cheap)
	if err != nil {
		t.Fatal(err)
	}

	ok, err := verifyPassword("old-params-password", encoded)
	if err != nil || !ok {
		t.Fatalf("hash made with older params should still verify: ok=%v err=%v", ok, err)
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	cases := map[string]string{
		"empty":           "",
		"wrong algorithm": "$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"missing parts":   "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ",
		"bad params":      "$argon2id$v=19$m=x,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"zero memory":     "$argon2id$v=19$m=0,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"bad salt":        "$argon2id$v=19$m=19456,t=2,p=1$!!!$a2V5a2V5",
		"empty key":       "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$",
		"wrong version":   "$argon2id$v=16$m=19456,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5",
	}

	for name, encoded := range cases {
		t.Run(name, func(t *testing.T) {
			ok, err := verifyPassword("anything", encoded)
			if err == nil || ok {
				t.Fatalf("expected an error and ok=false, got ok=%v err=%v", ok, err)
			}
		})
	}
}
