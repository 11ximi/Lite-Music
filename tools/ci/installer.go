package main

import (
	"context"

	"github.com/11ximi/lite-kit/packaging"
)

type installerEntry = packaging.InstallerEntry

func windowsInstallerScript(c config, outFile string, entries []installerEntry) string {
	return packaging.WindowsInstallerScript(c, outFile, entries)
}

func installerEntries(buildDir, exeName string) ([]installerEntry, error) {
	return packaging.InstallerEntries(buildDir, exeName)
}

func findMakensis() (string, error) {
	return packaging.FindMakensis()
}

func buildWindowsInstaller(ctx context.Context, c config, buildDir, goarch string) (string, error) {
	return packaging.BuildWindowsInstaller(ctx, c, buildDir, goarch)
}
