//go:build !linux || (!arm64 && !amd64)

// Package drm presents the menu through Linux DRM and KMS.
package drm

import (
	"errors"
	"image"
)

var errUnavailable = errors.New("DRM output requires Linux arm64 or amd64")

type Display struct{}

func Open(string, string) (*Display, error)                      { return nil, errUnavailable }
func (d *Display) Present(*image.RGBA, ...image.Rectangle) error { return errUnavailable }
func (d *Display) Mode() string                                  { return "" }
func (d *Display) Release() error                                { return errUnavailable }
func (d *Display) Acquire() error                                { return errUnavailable }
func (d *Display) Close() error                                  { return nil }
