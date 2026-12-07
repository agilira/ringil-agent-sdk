//go:build !unix

package serve

import "errors"

func syscallMkfifo(string) error { return errors.New("no FIFOs") }
