//go:build !linux && !darwin

package main

import "errors"

var errUnsupported = errors.New("no installer window on this platform")

func probe() error { return errUnsupported }

func run(*app, string) error { return errUnsupported }
