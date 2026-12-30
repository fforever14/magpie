package provider

import (
	"strings"
)

func certError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "certificate")
}
