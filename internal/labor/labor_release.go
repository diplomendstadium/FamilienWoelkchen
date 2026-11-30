//go:build !fw_testbuild

package labor

import "errors"

// Available meldet, ob dieser Build ein Laborprofil laden kann.
const Available = false

// Load ist im Releasebuild nicht möglich.
func Load(string) error {
	return errors.New("ein Laborprofil gibt es nur in Testbuilds")
}
