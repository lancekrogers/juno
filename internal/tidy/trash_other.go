//go:build !windows

package tidy

import "errors"

func recycle(string) (Trashed, error) { return Trashed{}, errors.New("not Windows") }
