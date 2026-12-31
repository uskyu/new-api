package common

import (
	"encoding/base64"
	"errors"
	"strings"
)

// NormalizeMediaBase64 validates the alphabet and padding without allocating a
// second copy of an already canonical (potentially very large) media payload.
func NormalizeMediaBase64(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.ContainsAny(s, "\r\n") {
		s = strings.NewReplacer("\r", "", "\n", "").Replace(s)
	}
	data := strings.TrimRight(s, "=")
	padding := len(s) - len(data)
	invalid := errors.New("invalid base64 media data")
	if len(data) == 0 || len(data)%4 == 1 || padding > 2 || (padding > 0 && len(s)%4 != 0) {
		return "", invalid
	}
	standard, urlSafe := false, false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9':
		case ch == '+' || ch == '/':
			standard = true
		case ch == '-' || ch == '_':
			urlSafe = true
		default:
			return "", invalid
		}
	}
	if standard && urlSafe {
		return "", invalid
	}
	if urlSafe {
		s = strings.NewReplacer("-", "+", "_", "/").Replace(s)
	}
	if len(s)%4 != 0 {
		s += "=="[:4-len(s)%4]
	}
	return s, nil
}

func DecodeMediaBase64(raw string) ([]byte, string, error) {
	s, err := NormalizeMediaBase64(raw)
	if err != nil {
		return nil, "", err
	}
	data, err := base64.StdEncoding.DecodeString(s)
	return data, s, err
}
