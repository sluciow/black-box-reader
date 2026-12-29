//go:build !windows

package irsdk

import "errors"

// Map is only real on Windows, where iRacing runs. Elsewhere the helper still builds, for tests and -demo.
type Map struct{ Mem []byte }

func Open() (*Map, error) { return nil, errors.New("iRacing only runs on Windows") }
func (m *Map) Close()     {}
