//go:build studio_release

package main

const developmentBuild = false
const simulatorHelp = ""

type simulatorSupport struct{}

func (*studio) startSim(launch) bool { return false }
func (*studio) simButton(lang)       {}
func (*studio) simOpen() bool        { return false }
func (*studio) closeSim()            {}
