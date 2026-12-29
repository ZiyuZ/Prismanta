package camera

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestRetryEject(t *testing.T) {
	for _, tc := range []struct {
		name   string
		busy   int
		result windows.Errno
		wait   time.Duration
		want   error
	}{
		{"available", 0, 0, 750 * time.Millisecond, nil},
		{"late release", 3, 0, 5 * time.Second, nil},
		{"last attempt", 4, 0, 7 * time.Second, nil},
		{"still busy", 5, 0, 7 * time.Second, windows.ERROR_BUSY},
		{"device changed", 1, windows.ERROR_DEVICE_NOT_CONNECTED, 1500 * time.Millisecond, windows.ERROR_DEVICE_NOT_CONNECTED},
		{"other failure", 0, windows.ERROR_GEN_FAILURE, 750 * time.Millisecond, windows.ERROR_GEN_FAILURE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var waited time.Duration
			var calls int
			var progress Progress
			err := retryEject(func(d time.Duration) { waited += d }, func() windows.Errno {
				calls++
				if calls <= tc.busy {
					return windows.ERROR_BUSY
				}
				return tc.result
			}, func(p Progress) { progress = p })
			if progress.Done != calls-1 || progress.Total != 5 {
				t.Fatal("incorrect attempt displayed", progress)
			}
			if err != tc.want || waited != tc.wait || calls != min(tc.busy+1, 5) {
				t.Fatalf("eject after %d attempts and %v: %v", calls, waited, err)
			}
		})
	}
}
