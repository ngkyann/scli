//go:build !windows

package main

import "errors"

func isDirInWindowsUserPath(string) bool {
	return false
}

func (a *app) updateWindowsUserPath(string, bool) error {
	return errors.New("tính năng install chỉ hỗ trợ Windows")
}

func (a *app) updateWindowsUserPathDetailed(string, bool) (pathUpdateResult, error) {
	return pathUpdateResult{}, errors.New("tính năng install chỉ hỗ trợ Windows")
}
