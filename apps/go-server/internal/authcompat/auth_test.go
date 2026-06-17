package authcompat

import "testing"

func TestVerifyJWTAcceptsTokenSignedByCurrentTypeScriptBackend(t *testing.T) {
	const secret = "postiz-secret"
	const token = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpZCI6InVzZXJfMSIsImVtYWlsIjoidXNlckBleGFtcGxlLmNvbSJ9.3cDPEaqJbNYOcKyzWQIxQcvohloOJxYBd6BxQAbhSNE"

	claims, err := VerifyJWT(token, secret)
	if err != nil {
		t.Fatalf("expected token to verify: %v", err)
	}

	if claims["id"] != "user_1" {
		t.Fatalf("expected id claim user_1, got %#v", claims["id"])
	}
	if claims["email"] != "user@example.com" {
		t.Fatalf("expected email claim user@example.com, got %#v", claims["email"])
	}
}

func TestVerifyJWTRejectsTamperedToken(t *testing.T) {
	const secret = "postiz-secret"
	const token = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpZCI6InVzZXJfMiIsImVtYWlsIjoidXNlckBleGFtcGxlLmNvbSJ9.3cDPEaqJbNYOcKyzWQIxQcvohloOJxYBd6BxQAbhSNE"

	if _, err := VerifyJWT(token, secret); err == nil {
		t.Fatal("expected tampered token to fail verification")
	}
}

func TestSignJWTProducesVerifiableHS256Token(t *testing.T) {
	const secret = "postiz-secret"
	token, err := SignJWT(map[string]any{
		"id":    "user_1",
		"email": "user@example.com",
	}, secret)
	if err != nil {
		t.Fatalf("expected sign to succeed: %v", err)
	}

	claims, err := VerifyJWT(token, secret)
	if err != nil {
		t.Fatalf("expected signed token to verify: %v", err)
	}
	if claims["id"] != "user_1" {
		t.Fatalf("expected id claim user_1, got %#v", claims["id"])
	}
}

func TestLegacyEncryptionMatchesCurrentTypeScriptBackend(t *testing.T) {
	const secret = "postiz-secret"
	const plaintext = "token-value"
	const ciphertext = "a184fc0eaed9c55d81f2c6e5c178b3c4"

	encrypted, err := FixedEncryption(plaintext, secret)
	if err != nil {
		t.Fatalf("expected encryption to succeed: %v", err)
	}
	if encrypted != ciphertext {
		t.Fatalf("expected ciphertext %q, got %q", ciphertext, encrypted)
	}

	decrypted, err := FixedDecryption(ciphertext, secret)
	if err != nil {
		t.Fatalf("expected decryption to succeed: %v", err)
	}
	if decrypted != plaintext {
		t.Fatalf("expected plaintext %q, got %q", plaintext, decrypted)
	}
}

func TestBcryptPasswordCompatibility(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("expected hash to succeed: %v", err)
	}
	if !ComparePassword(password, hash) {
		t.Fatal("expected password to match generated bcrypt hash")
	}
	if ComparePassword("wrong password", hash) {
		t.Fatal("expected wrong password to fail bcrypt comparison")
	}
}
