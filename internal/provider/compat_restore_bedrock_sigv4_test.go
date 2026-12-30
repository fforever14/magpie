package provider

import (
	"testing"
)

func awsProvider(t *testing.T, preset string) Provider {
	t.Helper()
	p, err := FromPreset(preset)
	if err != nil {
		t.Fatal(err)
	}
	p.Key = ""
	p.AccessKeyID, p.SecretAccessKey, p.SessionToken = "AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "FQoGZXIvYXdzEXAMPLETOKEN"
	return p
}
