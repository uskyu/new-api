package service

import (
	"strings"
	"testing"
	"time"
)

func TestImageCaptchaIsOneTimeAndCaseInsensitive(t *testing.T) {
	state := newImageCaptchaState()
	state.challenges["challenge"] = &imageCaptchaChallenge{answer: "AbC", expires: time.Now().Add(time.Minute)}
	if err := state.verify("challenge", " abc "); err != nil {
		t.Fatalf("expected valid response, got %v", err)
	}
	if err := state.verify("challenge", "abc"); err == nil || !strings.Contains(err.Error(), "已过期") {
		t.Fatalf("expected consumed challenge error, got %v", err)
	}
}

func TestImageCaptchaExpiresAndLimitsAttempts(t *testing.T) {
	state := newImageCaptchaState()
	state.challenges["expired"] = &imageCaptchaChallenge{answer: "1", expires: time.Now().Add(-time.Second)}
	if err := state.verify("expired", "1"); err == nil || !strings.Contains(err.Error(), "已过期") {
		t.Fatalf("expected expiration, got %v", err)
	}
	state.challenges["limited"] = &imageCaptchaChallenge{answer: "1", expires: time.Now().Add(time.Minute)}
	for i := 0; i < imageCaptchaMaxAttempts; i++ {
		if err := state.verify("limited", "wrong"); err == nil {
			t.Fatal("expected a wrong-answer error")
		}
	}
	if err := state.verify("limited", "1"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("expected exhausted challenge error, got %v", err)
	}
}
