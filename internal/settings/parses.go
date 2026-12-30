package settings

// Parses is how many times settings.json has been parsed in this process.
// It is a test-only hook retained for the cross-package tests in provider,
// gui and gateway that assert settings under Hold are not re-read for each
// lookup; there is no production API for the parse count.
func Parses() int64 { return parses.Load() }
