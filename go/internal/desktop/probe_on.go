//go:build nativeprobe

package desktop

import "os"

// browserArgs opens the web view's debugging port in the test build that CI
// makes for scripts/testing/g4i-native-first-launch.cjs. The distributed
// program is built without this file.
func browserArgs() []string {
	port := os.Getenv("ERIDION_NATIVE_PROBE_PORT")
	if port == "" {
		return nil
	}
	return []string{"--remote-debugging-port=" + port, "--remote-allow-origins=*"}
}
