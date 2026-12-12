package funcy

import (
	"crypto/rand"
	"encoding/base64"
	"math/big"
	"strings"
)

// GenerateToken creates a cryptographically random, URL-safe session token.
func GenerateToken(_ string) string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("funcy: crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

const validChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!'#$%&/()=?@*^<>-.:,;|[]{}"

// GenerateString returns a cryptographically random string of length n.
func GenerateString(n int) string {
	if n <= 0 {
		return ""
	}

	s := make([]byte, n)
	max := big.NewInt(int64(len(validChars)))
	for i := range n {
		num, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("funcy: crypto/rand failed: " + err.Error())
		}
		s[i] = validChars[num.Int64()]
	}
	return string(s)
}

const alphabet = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// Base6424 encodes src using the crypt-style 64-character alphabet.
func Base6424(src string) string {
	if len(src) == 0 {
		return ""
	}

	var buf strings.Builder
	buf.Grow((len(src)*4 + 2) / 3)
	for len(src) > 0 {
		switch len(src) {
		default:
			_ = buf.WriteByte(alphabet[src[0]&0x3f])
			_ = buf.WriteByte(alphabet[((src[0]>>6)|(src[1]<<2))&0x3f])
			_ = buf.WriteByte(alphabet[((src[1]>>4)|(src[2]<<4))&0x3f])
			_ = buf.WriteByte(alphabet[(src[2]>>2)&0x3f])
			src = src[3:]
		case 2:
			_ = buf.WriteByte(alphabet[src[0]&0x3f])
			_ = buf.WriteByte(alphabet[((src[0]>>6)|(src[1]<<2))&0x3f])
			_ = buf.WriteByte(alphabet[(src[1]>>4)&0x3f])
			src = src[2:]
		case 1:
			_ = buf.WriteByte(alphabet[src[0]&0x3f])
			_ = buf.WriteByte(alphabet[(src[0]>>6)&0x3f])
			src = src[1:]
		}
	}
	return buf.String()
}
