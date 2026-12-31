//go:build unix && !linux

package main

func publishProfile(stage, dest string) error { return publishReserved(stage, dest) }
