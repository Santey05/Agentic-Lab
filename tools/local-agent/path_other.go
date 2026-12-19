//go:build !windows

package main

func isReparse(path string) (bool, error) { return false, nil }
