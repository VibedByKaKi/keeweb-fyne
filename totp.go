package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// totpCode returns the current one-time code for an otpauth URL or a bare base32 secret, as KeeWeb shows it.
func totpCode(spec string, now time.Time) (string, error) {
	secret, digits, period := strings.TrimSpace(spec), 6, int64(30)
	if strings.HasPrefix(secret, "otpauth://") {
		u, err := url.Parse(secret)
		if err != nil {
			return "", err
		}
		q := u.Query()
		secret = q.Get("secret")
		if v, err := strconv.Atoi(q.Get("digits")); err == nil && v >= 6 && v <= 8 {
			digits = v
		}
		if v, err := strconv.ParseInt(q.Get("period"), 10, 64); err == nil && v > 0 {
			period = v
		}
	}
	secret = strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "=", "").Replace(secret))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(now.Unix()/period))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, code%mod), nil
}
