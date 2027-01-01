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
	keyBase    = 0x05232c32
	loaderBase = 0x0533f080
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

// A mismatched marker alone cannot identify the installed firmware version.
var ErrVersionMarker = fmt.Errorf("V1.5 marker mismatch: %w", ErrActivation)
var ErrVersion0151 = fmt.Errorf("%w (read 0x0151)", ErrVersionMarker)
var ErrRAMState = fmt.Errorf("unexpected RAM state: %w", ErrActivation)
var ErrRAMVerify = fmt.Errorf("RAM activation verification failed: %w", ErrActivation)
var ErrRAMTransfer = fmt.Errorf("RAM activation transfer failed: %w", ErrActivation)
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

type readStats struct{ timeouts, zeros int }

// A timed-out transfer can still carry valid bytes. Keep those bytes and
// count the timeout separately from a successful zero-length transfer.
func (r *readStats) receive(t transport, dst []byte, ms int) (int, error) {
	n, err := t.receive(dst, ms)
	if errors.Is(err, ErrTimeout) {
		r.timeouts++
		return n, nil
	}
	if err == nil && n == 0 {
		r.zeros++
	}
	return n, err
}

func (r readStats) incomplete() error {
	if r.timeouts != 0 {
		return ErrTimeout
	}
	return io.ErrUnexpectedEOF
}

func (s *session) exchange(frame []byte) (response []byte, err error) {
	if s.count >= commandLimit || (s.readTrial && frame[3] != 0x5c && frame[3] != 0x9b) {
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
	var header, body readStats
	for until := time.Now().Add(6 * time.Second); n == 0 && time.Now().Before(until); {
		if err = s.setup(1); err != nil {
			return nil, err
		}
		n, err = header.receive(s.transport, rx[:hdrSize], 800)
		if err != nil {
			return nil, err
		}
	}
	if n == 0 {
		return nil, fmt.Errorf("0/1 bytes (timeouts=%d, zero_reads=%d): %w", header.timeouts, header.zeros, header.incomplete())
	}
	copy(buf, rx[:n])
	cls := buf[0]
	headerBytes := n
	end := 1 + replySize(cls)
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
			got, e := body.receive(s.transport, rx[:size], 3000)
			if got > 0 {
				n += copy(buf[n:], rx[:got])
				empty = 0
			} else {
				empty++
			}
			if e != nil {
				err = e
				break
			}
		}
	}
	if err == nil && n < end {
		err = body.incomplete()
	}
	if err != nil {
		return nil, fmt.Errorf("class=%02x %d/%d bytes (header=%d, timeouts=%d, zero_reads=%d): %w", cls, n-1, end-1, headerBytes, body.timeouts, body.zeros, err)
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
			Timeouts:    header.timeouts + body.timeouts,
			ZeroReads:   header.zeros + body.zeros,
			Elapsed:     time.Since(started),
		})
	}
	return buf[1:end], nil
}

func (s *session) block(base uint32) ([]byte, error) {
	if base != stageBase && base != mountBase && base != keyBase && base != loaderBase {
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
func (s *session) readAnchor(anchor uint32) (uint16, error) {
	frame := make([]byte, 16)
	frame[0], frame[3] = 8, 0x9b
	le.PutUint32(frame[4:], anchor)
	b, err := s.exchange(frame)
	if err != nil {
		return 0, err
	}
	if len(b) < 6 {
		return 0, io.ErrUnexpectedEOF
	}
	return le.Uint16(b[4:]), nil
}
func (s *session) checkAnchor(anchor uint32) error {
	marker, err := s.readAnchor(anchor)
	if err != nil {
		return err
	}
	if marker != 0x0150 {
		if marker == 0x0151 {
			return ErrVersion0151
		}
		return fmt.Errorf("%w (read 0x%04X)", ErrVersionMarker, marker)
	}
	return nil
}
func (s *session) checkRAMAnchor(anchor uint32) (uint16, error) {
	marker, err := s.readAnchor(anchor)
	if err != nil {
		return 0, err
	}
	if marker != 0x0150 && marker != 0x0151 {
		return 0, fmt.Errorf("%w (read 0x%04X)", ErrVersionMarker, marker)
	}
	return marker, nil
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

// Both diagnostics and activation start with the same four reads in the same order.
func (s *session) preflight(afterRead func()) ([]byte, []byte, error) {
	stage, err := s.block(stageBase)
	if err != nil {
		return nil, nil, err
	}
	afterRead()
	mount, err := s.block(mountBase)
	if err != nil {
		return nil, nil, err
	}
	afterRead()
	var first uint16
	for i, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		marker, err := s.checkRAMAnchor(anchor)
		if err != nil {
			return nil, nil, err
		}
		if i == 0 {
			first = marker
		} else if marker != first {
			return nil, nil, fmt.Errorf("%w (read 0x%04X vs 0x%04X)", ErrVersionMarker, first, marker)
		}
		afterRead()
	}
	return stage, mount, nil
}

func runSession(device transport, expected Progress, inspect bool, pause func(time.Duration), report func(Progress)) (Activation, error) {
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	stage, mount, err := s.preflight(func() { pause(writeDelay) })
	if err != nil {
		return Activation{}, err
	}
	todo, installed, err := remaining(stage, mount)
	if err != nil {
		return Activation{}, ErrRAMState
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
			return Activation{}, fmt.Errorf("stage: %w", ErrRAMVerify)
		}
		if len(left) != 0 {
			return Activation{State: Interrupted}, fmt.Errorf("%w: verified %d/%d stage words: %w", ErrRAMVerify, stageWords-len(left), stageWords, io.ErrUnexpectedEOF)
		}
		pause(writeDelay)
	}
	for i := stageWords; i < stageWords+2; i++ {
		if err = s.writeSlot(i); err != nil {
			return Activation{}, fmt.Errorf("%w: final write %d: %w", ErrRAMTransfer, i-stageWords+1, err)
		}
		pause(writeDelay)
	}
	mount, err = s.block(mountBase)
	if err != nil {
		return Activation{}, fmt.Errorf("%w: final read: %w", ErrRAMTransfer, err)
	}
	if _, ok, err := remaining(stage, mount); err != nil || !ok {
		return Activation{}, fmt.Errorf("final: %w", ErrRAMVerify)
	}
	return Activation{State: Installed}, nil
}
