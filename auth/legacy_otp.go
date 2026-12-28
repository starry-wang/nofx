package auth

import "github.com/pquerna/otp/totp"

func VerifyOTP(secret, code string) bool {
	return secret != "" && len(code) == 6 && totp.Validate(code, secret)
}
func GenerateOTPSecret() (string, error) {
	k, e := totp.Generate(totp.GenerateOpts{Issuer: "Starry", AccountName: "legacy"})
	if e != nil {
		return "", e
	}
	return k.Secret(), nil
}
