package servicetoken

import "testing"

// What a service token costs: signed fresh, and handed out again for the same assertion and service.
func BenchmarkSign(b *testing.B) {
	s, _ := pair(b)
	a := member()
	b.Run("fresh", func(b *testing.B) {
		fresh, _ := NewSigner(s.key.Seed())
		fresh.issued = newCache[string](1) // every call misses: sign each time
		for b.Loop() {
			fresh.issued.entries = map[string]entry[string]{}
			if _, err := fresh.Sign("tenants", a); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("reused", func(b *testing.B) {
		for b.Loop() {
			if _, err := s.Sign("tenants", a); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// What checking one costs: verified fresh, and accepted again from memory.
func BenchmarkVerify(b *testing.B) {
	s, v := pair(b)
	token, _ := s.Sign("tenants", member())
	b.Run("fresh", func(b *testing.B) {
		for b.Loop() {
			if _, err := NewVerifier(s.PublicKey()).Verify(token, "tenants"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("remembered", func(b *testing.B) {
		for b.Loop() {
			if _, err := v.Verify(token, "tenants"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
