package service

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/mojocn/base64Captcha"
)

const (
	imageCaptchaTTL          = 5 * time.Minute
	imageCaptchaMaxAttempts  = 5
	imageCaptchaExpiredError = "验证码不存在或已过期"
	imageCaptchaEmptyError   = "验证码参数为空"
	imageCaptchaWrongError   = "验证码错误，请重新输入"
	imageCaptchaTooManyError = "验证码错误次数过多，请重新获取"
)

type imageCaptchaChallenge struct {
	answer   string
	expires  time.Time
	attempts int
}

// imageCaptchaState keeps short-lived, one-time challenges in this process.
// Deployments with multiple application replicas should use sticky routing or
// move this store to shared storage.
type imageCaptchaState struct {
	mu         sync.Mutex
	challenges map[string]*imageCaptchaChallenge
}

func newImageCaptchaState() *imageCaptchaState {
	return &imageCaptchaState{challenges: make(map[string]*imageCaptchaChallenge)}
}

type imageCaptchaStore struct{ state *imageCaptchaState }

func (s imageCaptchaStore) Set(id, answer string) error {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()
	challenge := &imageCaptchaChallenge{answer: answer, expires: time.Now().Add(imageCaptchaTTL)}
	s.state.challenges[id] = challenge
	time.AfterFunc(imageCaptchaTTL, func() {
		s.state.mu.Lock()
		defer s.state.mu.Unlock()
		if s.state.challenges[id] == challenge {
			delete(s.state.challenges, id)
		}
	})
	return nil
}

func (s imageCaptchaStore) Get(id string, clear bool) string {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()
	challenge, ok := s.state.challenges[id]
	if !ok || time.Now().After(challenge.expires) {
		delete(s.state.challenges, id)
		return ""
	}
	if clear {
		delete(s.state.challenges, id)
	}
	return challenge.answer
}

func (s imageCaptchaStore) Verify(id, answer string, _ bool) bool {
	return s.state.verify(id, answer) == nil
}

func (s *imageCaptchaState) generate(kind string) (id, imageData string, err error) {
	captcha := base64Captcha.NewCaptcha(imageCaptchaDriver(kind), imageCaptchaStore{state: s})
	id, imageData, _, err = captcha.Generate()
	return id, imageData, err
}

func imageCaptchaDriver(kind string) base64Captcha.Driver {
	if kind == "digit" {
		return base64Captcha.NewDriverDigit(80, 240, 4, 0.7, 80)
	}
	return base64Captcha.NewDriverMath(80, 240, 6,
		base64Captcha.OptionShowSineLine|base64Captcha.OptionShowSlimeLine,
		nil, nil, nil)
}

func (s *imageCaptchaState) verify(id, answer string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(answer) == "" {
		return errors.New(imageCaptchaEmptyError)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	challenge, ok := s.challenges[id]
	if !ok || time.Now().After(challenge.expires) {
		delete(s.challenges, id)
		return errors.New(imageCaptchaExpiredError)
	}
	if challenge.attempts >= imageCaptchaMaxAttempts {
		delete(s.challenges, id)
		return errors.New(imageCaptchaTooManyError)
	}
	if !strings.EqualFold(strings.TrimSpace(challenge.answer), strings.TrimSpace(answer)) {
		challenge.attempts++
		if challenge.attempts >= imageCaptchaMaxAttempts {
			delete(s.challenges, id)
		}
		return errors.New(imageCaptchaWrongError)
	}
	delete(s.challenges, id)
	return nil
}
