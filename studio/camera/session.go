package camera

import (
	"errors"
	"fmt"
	"io"
	"time"
)

// Only the fixed G100D V1.5 installation is supported. No user-supplied
// addresses, instructions or service commands cross the public API.
const (
	stageBase  = 0x05275914
	mountBase  = 0x04c4cb16
	stageWords = 44
	// Bound one complete installation to preflight, stage, and mount verification.
	commandLimit = 4 + stageWords + 1 + 2 + 1
	// Retain the inter-write pacing used by the original installer, plus a
	// short intra-command stage gap so the G100D finishes Bulk OUT / 1-byte
	// header completion before the next setup(1) arrives on EP0.
	writeDelay = 75 * time.Millisecond
	stageDelay = 30 * time.Millisecond
)

var ErrActivation = errors.New("unexpected G100D firmware or activation state")
var ErrTimeout = errors.New("USB transfer timeout")

// Existing 88-byte Stage 1. Preserve stock volume registration, cache
// maintenance, length and magic checks and the aligned stock call frame.
var installation = func() [stageWords + 2]uint16 {
	words := [stageWords + 2]uint16{
		0xb570, 0xf5d6, 0xf2ed, 0x4c0e, 0xf44f, 0x25e0,
		0x4620, 0x4629, 0xf4ae, 0xeb94, 0xa00c, 0x4621,
		0x462a, 0xf7af, 0xf66c, 0x2808, 0xdb0c, 0x4620,
		0x4629, 0xf4ae, 0xeb8a, 0x6820, 0x4905, 0x4288,
		0xd104, 0xf4ae, 0xec98, 0x2001, 0x1d61, 0x4788,
		0xbd70, 0xbf00, 0x0000, 0x0538, 0x3147, 0x3030,
		stageWords: 0xf228, 0xf6fd,
	}
	const path = "A:\\PRISM\\FW.BIN\x00"
	for i := 0; i < len(path); i += 2 {
		words[36+i/2] = uint16(path[i]) | uint16(path[i+1])<<8
	}
	return words
}()

type transport interface {
	packetSize() int
	setup(uint16) error
	send([]byte) error
	receive([]byte, int) (int, error)
}

func replySize(class byte) int {
	switch class {
	case 1:
		return 1030
	case 2:
		return 32774
	case 3:
		return 8198
	case 4:
		return 4102
	case 5:
		return 106
	case 16:
		return 262
	}
	return 16
}

type commandTrace struct {
	Index       int
	Op          byte
	Class       byte
	HeaderBytes int
	BodyBytes   int
	Expected    int
	Controls    int
	Timeouts    int
	ZeroReads   int
	Elapsed     time.Duration
}

type session struct {
	transport
	count, controls int
	readTrial       bool
	stageDelay      time.Duration
	exactRead       bool
	pause           func(time.Duration)
	trace           func(commandTrace)
}

func (s *session) setup(index uint16) error {
	s.controls++
	return s.transport.setup(index)
}

func (s *session) waitStage() {
	if s.stageDelay > 0 && s.pause != nil {
		s.pause(s.stageDelay)
	}
}

func (s *session) exchange(frame []byte) (response []byte, err error) {
	if s.readTrial {
		if s.count >= readTrialSize || (frame[3] != 0x5c && frame[3] != 0x9b) {
			return nil, ErrActivation
		}
	} else if s.count >= commandLimit {
		return nil, ErrActivation
	}
	packet := s.packetSize()
	if packet <= 0 || packet > 1024 {
		return nil, ErrInvalid
	}
	s.count++
	started := time.Now()
	phase := "setup"
	defer func() {
		if err != nil {
			err = fmt.Errorf("command #%d op=%02x %s (%s, %d control requests): %w", s.count, frame[3], phase, time.Since(started).Round(time.Millisecond), s.controls, err)
		}
	}()
	frame[2] = 0xff
	for _, b := range frame[1 : len(frame)-2] {
		frame[len(frame)-2] += b
	}
	if err := s.setup(0); err != nil {
		return nil, err
	}
	phase = "send"
	if err := s.send(frame); err != nil {
		return nil, err
	}
	s.waitStage()
	// Use an aligned scratch buffer for every Bulk IN call so WinUSB never
	// receives an odd/unaligned slice address when reading the body.
	phase = "response header"
	buf := make([]byte, 1+replySize(2)+packet)
	rx := make([]byte, replySize(2)+packet)
	hdrSize := packet
	if s.exactRead {
		hdrSize = 1
	}
	n := 0
	headerTimeouts, headerZeros := 0, 0
	for until := time.Now().Add(6 * time.Second); n == 0 && time.Now().Before(until); {
		if err = s.setup(1); err != nil {
			return nil, err
		}
		got, e := s.receive(rx[:hdrSize], 800)
		if got > 0 {
			n = copy(buf, rx[:got])
			if e != nil && !errors.Is(e, ErrTimeout) {
				return nil, e
			}
			break
		}
		if errors.Is(e, ErrTimeout) {
			headerTimeouts++
			continue
		}
		if e != nil {
			return nil, e
		}
		headerZeros++
	}
	if n == 0 {
		cause := io.ErrUnexpectedEOF
		if headerTimeouts > 0 {
			cause = ErrTimeout
		}
		return nil, fmt.Errorf("0/1 bytes (timeouts=%d, zero_reads=%d): %w", headerTimeouts, headerZeros, cause)
	}
	cls := buf[0]
	headerBytes := n
	end := 1 + replySize(cls)
	bodyTimeouts, bodyZeros := 0, 0
	if n < end {
		phase = "response body"
		// The G100D protocol sends a separate 1-byte class packet and waits for a
		// second setup(1) before sending the body. If more than 1 byte already
		// arrived, the body is coalesced in flight; do not issue setup(1) mid-body.
		if headerBytes == 1 {
			s.waitStage()
			if err = s.setup(1); err != nil {
				return nil, err
			}
		}
		deadline := time.Now().Add(6*time.Second + time.Duration((end-1)/20)*time.Millisecond)
		for empty := 0; n < end && empty < 4 && time.Now().Before(deadline); {
			size := end - n
			if !s.exactRead {
				size = (size + packet - 1) / packet * packet
			}
			got, e := s.receive(rx[:size], 3000)
			if got > 0 {
				n += copy(buf[n:], rx[:got])
				empty = 0
			}
			if errors.Is(e, ErrTimeout) {
				bodyTimeouts++
				if got == 0 {
					empty++
				}
				continue
			}
			if e != nil {
				return nil, fmt.Errorf("class=%02x %d/%d bytes (header=%d, timeouts=%d, zero_reads=%d): %w", cls, n-1, end-1, headerBytes, bodyTimeouts, bodyZeros, e)
			}
			if got == 0 {
				bodyZeros++
				empty++
			}
		}
	}
	if n < end {
		cause := io.ErrUnexpectedEOF
		if bodyTimeouts > 0 {
			cause = ErrTimeout
		}
		return nil, fmt.Errorf("class=%02x %d/%d bytes (header=%d, timeouts=%d, zero_reads=%d): %w", cls, n-1, end-1, headerBytes, bodyTimeouts, bodyZeros, cause)
	}
	if s.trace != nil {
		s.trace(commandTrace{
			Index:       s.count,
			Op:          frame[3],
			Class:       cls,
			HeaderBytes: headerBytes,
			BodyBytes:   n - 1,
			Expected:    end - 1,
			Controls:    s.controls,
			Timeouts:    headerTimeouts + bodyTimeouts,
			ZeroReads:   headerZeros + bodyZeros,
			Elapsed:     time.Since(started),
		})
	}
	return buf[1:end], nil
}

func (s *session) block(base uint32) ([]byte, error) {
	if base != stageBase && base != mountBase {
		return nil, ErrActivation
	}
	start := base &^ 255
	frame := make([]byte, 1030)
	frame[0], frame[3] = 1, 0x5c
	le.PutUint32(frame[4:], start)
	le.PutUint32(frame[8:], start+1024)
	b, err := s.exchange(frame)
	if err != nil {
		return nil, err
	}
	if len(b) < 1028 {
		return nil, fmt.Errorf("command #%d block reply %d bytes: %w", s.count, len(b), io.ErrUnexpectedEOF)
	}
	return b[4+(base-start) : 1028], nil
}
func (s *session) checkAnchor(anchor uint32) error {
	frame := make([]byte, 16)
	frame[0], frame[3] = 8, 0x9b
	le.PutUint32(frame[4:], anchor)
	b, err := s.exchange(frame)
	if err != nil {
		return err
	}
	if le.Uint16(b[4:]) != 0x0150 {
		return ErrActivation
	}
	return nil
}
func (s *session) writeSlot(i int) error {
	if i < 0 || i >= len(installation) {
		return ErrActivation
	}
	addr := uint32(stageBase + 2*i)
	if i >= stageWords {
		addr = uint32(mountBase + 2*(i-stageWords))
	}
	frame := make([]byte, 16)
	frame[0], frame[3] = 8, 0x9c
	le.PutUint32(frame[4:], addr)
	le.PutUint16(frame[8:], installation[i])
	_, err := s.exchange(frame)
	return err
}

func remaining(stage, mount []byte) ([]int, bool, error) {
	words := installation[:]
	if len(stage) < 2*stageWords || len(mount) < 4 {
		return nil, false, ErrActivation
	}
	installed := le.Uint16(mount) == words[stageWords] && le.Uint16(mount[2:]) == words[stageWords+1]
	if !installed && le.Uint32(mount) != 0xf9edf7ff {
		return nil, false, ErrActivation
	}
	var todo []int
	for i, want := range words[:stageWords] {
		v := le.Uint16(stage[i*2:])
		if v == want {
			continue
		}
		if installed || v != 0xffff {
			return nil, false, ErrActivation
		}
		todo = append(todo, i)
	}
	return todo, installed, nil
}

type Progress struct{ Done, Total int }

type ActivationState string

const (
	Pending     ActivationState = "pending"
	Interrupted ActivationState = "interrupted"
	Installed   ActivationState = "installed"
)

type Activation struct {
	State    ActivationState
	Progress Progress
}

func runSession(device transport, expected Progress, inspect bool, pause func(time.Duration), report func(Progress)) (Activation, error) {
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	stage, err := s.block(stageBase)
	if err != nil {
		return Activation{}, err
	}
	pause(writeDelay)
	mount, err := s.block(mountBase)
	if err != nil {
		return Activation{}, err
	}
	pause(writeDelay)
	for _, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		if err = s.checkAnchor(anchor); err != nil {
			return Activation{}, err
		}
		pause(writeDelay)
	}
	todo, installed, err := remaining(stage, mount)
	if err != nil {
		return Activation{}, err
	}
	done := stageWords - len(todo)
	if expected.Total != 0 && expected != (Progress{done, stageWords}) {
		return Activation{}, ErrActivation
	}
	if inspect {
		status := Pending
		if installed {
			status = Installed
		}
		return Activation{status, Progress{done, stageWords}}, nil
	}
	if installed {
		return Activation{State: Installed}, nil
	}
	if len(todo) > 0 {
		for j, i := range todo {
			if err = s.writeSlot(i); err != nil {
				// Even the first write may have landed before its reply was lost.
				// Reconcile against RAM on reconnect, never a guessed offset.
				return Activation{State: Interrupted}, fmt.Errorf("stage word %d/%d: %w", i+1, stageWords, err)
			}
			if report != nil {
				report(Progress{done + j + 1, stageWords})
			}
			pause(writeDelay)
		}
		stage, err = s.block(stageBase)
		if err != nil {
			return Activation{State: Interrupted}, err
		}
		left, _, err := remaining(stage, mount)
		if err != nil {
			return Activation{}, err
		}
		if len(left) != 0 {
			return Activation{State: Interrupted}, fmt.Errorf("verified %d/%d stage words: %w", stageWords-len(left), stageWords, io.ErrUnexpectedEOF)
		}
		pause(writeDelay)
	}
	for i := stageWords; i < stageWords+2; i++ {
		if err = s.writeSlot(i); err != nil {
			return Activation{}, fmt.Errorf("%w: %v", ErrActivation, err)
		}
		pause(writeDelay)
	}
	mount, err = s.block(mountBase)
	if err != nil {
		return Activation{}, fmt.Errorf("%w: %v", ErrActivation, err)
	}
	if _, ok, err := remaining(stage, mount); err != nil || !ok {
		return Activation{}, ErrActivation
	}
	return Activation{State: Installed}, nil
}
