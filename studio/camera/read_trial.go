package camera

import (
	"fmt"
	"time"
)

// Stop at the number of commands a fresh installation would need in
// one session. This is a read-only sample, not a measured write limit.
const readTrialSize = 4 + stageWords + 1 + 2 + 1

type ReadTrial struct {
	Completed, Target, Controls int
	EndpointOut, EndpointIn     byte
	PacketSize                  int
}

type ReadTrialOptions struct {
	Delay         time.Duration
	StageDelay    time.Duration
	PacePreflight bool
	ExactRead     bool
	Log           func(string)
}

func runReadTrial(device transport, pause func(time.Duration)) (ReadTrial, error) {
	return runReadTrialWithOptions(device, pause, ReadTrialOptions{
		Delay:         writeDelay,
		StageDelay:    stageDelay,
		PacePreflight: true,
	})
}

func runReadTrialWithOptions(device transport, pause func(time.Duration), opts ReadTrialOptions) (ReadTrial, error) {
	s := session{
		transport:  device,
		readTrial:  true,
		stageDelay: opts.StageDelay,
		exactRead:  opts.ExactRead,
		pause:      pause,
	}
	if opts.Log != nil {
		s.trace = func(tr commandTrace) {
			opts.Log(fmt.Sprintf("#%02d op=%02x cls=%02x hdr=%d body=%d/%d ctrl=%d to=%d zlp=%d %s",
				tr.Index, tr.Op, tr.Class, tr.HeaderBytes, tr.BodyBytes, tr.Expected,
				tr.Controls, tr.Timeouts, tr.ZeroReads, tr.Elapsed.Round(time.Millisecond)))
		}
	}
	err := s.readSequence(pause, opts.Delay, opts.PacePreflight)
	completed := s.count
	if err != nil && completed > 0 {
		completed--
	}
	result := ReadTrial{
		Completed:  completed,
		Target:     readTrialSize,
		Controls:   s.controls,
		PacketSize: device.packetSize(),
	}
	if ep, ok := device.(interface{ endpoints() (byte, byte, int) }); ok {
		result.EndpointOut, result.EndpointIn, result.PacketSize = ep.endpoints()
	}
	return result, err
}

// Keep the response sizes and pacing of the installer. Substitute a
// fixed version read for each write, stopping at the first error.
func (s *session) readSequence(pause func(time.Duration), delay time.Duration, pacePreflight bool) error {
	stepPause := func() {
		if pacePreflight && delay > 0 {
			pause(delay)
		}
	}
	if _, err := s.block(stageBase); err != nil {
		return err
	}
	stepPause()
	if _, err := s.block(mountBase); err != nil {
		return err
	}
	stepPause()
	if err := s.checkAnchor(0x04b181e2); err != nil {
		return err
	}
	stepPause()
	if err := s.checkAnchor(0x04b60000); err != nil {
		return err
	}
	stepPause()
	for _, batch := range []struct {
		count int
		base  uint32
	}{{stageWords, stageBase}, {2, mountBase}} {
		for range batch.count {
			if err := s.checkAnchor(0x04b181e2); err != nil {
				return err
			}
			if delay > 0 {
				pause(delay)
			}
		}
		if _, err := s.block(batch.base); err != nil {
			return err
		}
		stepPause()
	}
	return nil
}
