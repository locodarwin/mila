package config

import (
	"strings"
	"testing"
)

func TestAnAddressThatCantBeReadIsNotShown(t *testing.T) {
	c := Config{SMTPURL: "smtp://mila:hunter%2@mail.example.com:587"}.Redacted()
	if strings.Contains(c.SMTPURL, "hunter") {
		t.Errorf("shown as %s", c.SMTPURL)
	}
}
