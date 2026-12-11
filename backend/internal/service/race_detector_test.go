package service

import "runtime/debug"

func raceDetectorEnabled() bool {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				return true
			}
		}
	}
	return false
}
