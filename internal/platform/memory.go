// Package platform delegates OS-level runtime helpers to github.com/11ximi/lite-kit/platform.
package platform

import kitplatform "github.com/11ximi/lite-kit/platform"

// TrimProcessMemory returns unused Go heap pages and requests OS working-set trimming.
func TrimProcessMemory() { kitplatform.TrimProcessMemory() }
