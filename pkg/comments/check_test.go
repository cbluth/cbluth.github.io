package comments

import (
	"crypto/sha256"
	"strconv"
	"testing"
	"time"
)

// solve finds a nonce for challenge at bits, as the browser does.
func solve(challenge string, bits int) string {
	for n := 0; ; n++ {
		s := strconv.Itoa(n)
		if ZeroBits(sha256.Sum256([]byte(challenge+":"+s))) >= bits {
			return s
		}
	}
}

func TestCheck(t *testing.T) {
	c := NewChecker()
	now := time.Unix(1_800_000_000, 0)
	ch := c.Challenge("hello-world", 10, now)
	n := solve(ch, 10)

	if err := c.Verify(ch, n, "other-post", now); err != ErrCheck {
		t.Fatalf("other post: %v", err)
	}
	if err := c.Verify(ch, n, "hello-world", now.Add(ChallengeTTL)); err != ErrExpired {
		t.Fatalf("expired: %v", err)
	}
	bad := n + "0"
	if ZeroBits(sha256.Sum256([]byte(ch+":"+bad))) < 10 {
		if err := c.Verify(ch, bad, "hello-world", now); err != ErrCheck {
			t.Fatalf("unsolved: %v", err)
		}
	}
	if err := c.Verify(ch[:len(ch)-2]+"AA", n, "hello-world", now); err != ErrCheck {
		t.Fatalf("forged: %v", err)
	}
	if err := NewChecker().Verify(ch, n, "hello-world", now); err != ErrCheck {
		t.Fatalf("another server's: %v", err)
	}
	if err := c.Verify(ch, n, "hello-world", now); err != nil {
		t.Fatalf("solved: %v", err)
	}
	if err := c.Verify(ch, n, "hello-world", now); err != ErrCheck {
		t.Fatalf("used twice: %v", err)
	}
}

func TestZeroBitsAndAnswer(t *testing.T) {
	var h [32]byte
	h[1] = 0x10
	if ZeroBits(h) != 11 {
		t.Fatalf("ZeroBits: %d", ZeroBits(h))
	}
	if !Answer("  Cobin.IO ", "cobin.io") || Answer("x", "") || Answer("cobin", "cobin.io") {
		t.Fatal("Answer")
	}
}
