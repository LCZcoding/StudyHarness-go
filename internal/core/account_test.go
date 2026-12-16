package core

import (
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEmailChallengeScopeAndExpiry(t *testing.T) {
	s := newEmailService(&platform.App{})
	const email = "reader@example.com"
	if normalizedEmail(" Reader@EXAMPLE.com ") != email || normalizedEmail("reader@example.com\r\nBcc: test@example.com") != "" {
		t.Fatal("address normalization")
	}
	key := "register:" + email
	good := emailChallenge{"123456", time.Now().Add(time.Minute), 5}
	verify := func(key, code string) bool { return s.verify(httptest.NewRecorder(), key, code) }
	s.codes[key] = good
	if verify("reset:"+email, "123456") || !verify(key, "123456") || verify(key, "123456") {
		t.Fatal("wrong scope or replay")
	}
	s.codes[key] = good
	for range 5 {
		if verify(key, "654321") {
			t.Fatal("wrong code")
		}
	}
	if verify(key, "123456") {
		t.Fatal("retry limit")
	}
	s.codes[key] = emailChallenge{"123456", time.Now().Add(-time.Minute), 5}
	if verify(key, "123456") {
		t.Fatal("expired code")
	}
}
