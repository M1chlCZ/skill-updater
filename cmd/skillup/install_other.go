//go:build !darwin && !linux

package main

import "errors"

func publishInstall(_, _ string) error {
	return errors.New("installing from the dashboard requires macOS or Linux")
}
