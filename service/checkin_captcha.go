package service

var checkinCaptcha = newImageCaptchaState()

// GenerateCheckinCaptcha creates a self-hosted check-in challenge.
func GenerateCheckinCaptcha(kind string) (id, imageData string, err error) {
	return checkinCaptcha.generate(kind)
}

// VerifyCheckinCaptcha validates and consumes a one-time check-in challenge.
func VerifyCheckinCaptcha(id, answer string) error {
	return checkinCaptcha.verify(id, answer)
}
