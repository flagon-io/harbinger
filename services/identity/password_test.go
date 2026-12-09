package identity

import "testing"

// A hash carries its own salt and parameters: two hashes of one password differ, and each checks only that password.
func TestPasswordHash(t *testing.T) {
	a, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := hashPassword("correct horse battery staple")
	if a == b {
		t.Error("two hashes of one password are the same: no salt")
	}
	if ok, err := passwordMatches(a, "correct horse battery staple"); !ok || err != nil {
		t.Errorf("the password: %v %v", ok, err)
	}
	if ok, _ := passwordMatches(a, "Correct horse battery staple"); ok {
		t.Error("another password matched")
	}
	if _, err := passwordMatches("$2a$10$notargon", "x"); err == nil {
		t.Error("a hash of another kind: want an error")
	}
}
