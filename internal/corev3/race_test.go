//go:build race

package corev3

func init() { RaceEnabledForTest = true }
