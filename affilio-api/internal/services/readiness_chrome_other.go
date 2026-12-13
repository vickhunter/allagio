//go:build !linux

package services

func NewReadinessChrome(string) ReadinessRenderer { return nil }
