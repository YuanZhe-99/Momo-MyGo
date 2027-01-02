//go:build !darwin

package momo

// PrepareHeadlessSecrets leaves the platform's credential availability probe unchanged.
func PrepareHeadlessSecrets() bool { return true }
