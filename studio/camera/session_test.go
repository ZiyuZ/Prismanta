package camera

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDriverScope(t *testing.T) {
	const service = "USB\\VID_04DA&PID_2370"
	const storage = "USB\\VID_04DA&PID_2372"
	for _, v := range []struct {
		id, name string
		problem  uint32
		want     int
	}{
		{service, "", 0, 3}, {service, "WinUSB", 0, 4}, {strings.ToLower(service), "winusb", 0, 4},
		{service, "WinUSB", 28, 3}, {storage, "WinUSB", 0, 1}, {service + "&MI_00", "WinUSB", 0, 0},
		{service + "0", "", 0, 0}, {"USB\\VID_04DA&PID_1234", "", 0, 0},
	} {
		if got := classify([]string{"USB\\OTHER", v.id}, v.name, v.problem); got != v.want {
			t.Errorf("%v: %d", v, got)
		}
	}
	inf, err := os.ReadFile("../driver/prismanta.inf")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for line := range strings.Lines(strings.ToUpper(string(inf))) {
		if strings.Contains(line, "USB\\") {
			ids = append(ids, strings.TrimSpace(line))
		}
	}
	if len(ids) != 1 || ids[0] != "%CAMERA%=SERVICE,"+service {
		t.Fatalf("driver scope %q", ids)
	}
	for _, path := range []string{"", "X", "X:\\DCIM", "0:\\", "\\\\server\\share"} {
		if _, err := Reader(path)(); err == nil {
			t.Fatal("invalid reader", path)
		}
	}
}

// Only pretend storage for the two fixed blocks and two version words.
type fixture struct {
	stage, mount, reply     []byte
	version                 uint16
	writes, commands, reads int
	failAt, ignoreAt        int
}

func newFixture() *fixture {
	return &fixture{stage: bytes.Repeat([]byte{255}, 1024), mount: []byte{255, 247, 237, 249}, version: 0x150}
}
func (f *fixture) setup(index uint16) error {
	if index == 1 {
		f.reads++
	}
	return nil
}
func (f *fixture) send(frame []byte) error {
	f.commands++
	var sum byte
	for _, b := range frame[1 : len(frame)-2] {
		sum += b
	}
	if frame[2] != 255 || sum != frame[len(frame)-2] || len(frame) != replySize(frame[0]) {
		return ErrInvalid
	}
	f.reply = make([]byte, len(frame)+1)
	f.reply[0] = frame[0]
	addr := le.Uint32(frame[4:])
	switch frame[3] {
	case 0x5c:
		if le.Uint32(frame[8:]) != addr+1024 {
			return ErrInvalid
		}
		switch addr {
		case stageBase &^ 255:
			copy(f.reply[5+(stageBase&255):], f.stage)
		case mountBase &^ 255:
			copy(f.reply[5+(mountBase&255):], f.mount)
		default:
			return ErrInvalid
		}
	case 0x9b:
		if addr != 0x04b181e2 && addr != 0x04b60000 {
			return ErrInvalid
		}
		le.PutUint16(f.reply[5:], f.version)
	case 0x9c:
		f.writes++
		if f.writes == f.failAt {
			return io.ErrUnexpectedEOF
		}
		if f.ignoreAt == f.writes {
			return nil
		}
		if addr%2 != 0 {
			return ErrInvalid
		}
		switch {
		case addr >= stageBase && addr < stageBase+88:
			copy(f.stage[addr-stageBase:], frame[8:10])
		case addr == mountBase || addr == mountBase+2:
			copy(f.mount[addr-mountBase:], frame[8:10])
		default:
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}
func (f *fixture) packetSize() int { return 64 }
func (f *fixture) receive(dst []byte, _ int) (int, error) {
	if len(dst)%f.packetSize() != 0 {
		return 0, ErrInvalid
	}
	n := copy(dst, f.reply)
	f.reply = f.reply[n:]
	return n, nil
}
func (f *fixture) run(p Progress, inspect bool) (Activation, error) {
	return runSession(f, p, inspect, func(time.Duration) {}, nil)
}

func TestSingleSession(t *testing.T) {
	f := newFixture()
	count := 0
	observe := func(p Progress) {
		count++
		if p.Done != count || p.Total != 44 {
			t.Fatal("invalid activation progress", p)
		}
	}
	// The G100D sends the header in a separate transfer.
	device := &packetFixture{fixture: f, packet: 512, split: true}
	got, err := runSession(device, Progress{}, false, func(time.Duration) {}, observe)
	if err != nil || got.State != Installed || f.commands != 52 || f.writes != 46 || count != 44 || f.reads != 104 {
		t.Fatal(got, err, f.commands, f.writes, f.reads, count)
	}
	if string(f.stage[72:88]) != "A:\\PRISM\\FW.BIN\x00" {
		t.Fatal("wrong card path")
	}
	if got, err := f.run(Progress{}, false); err != nil || got.State != Installed || f.writes != 46 {
		t.Fatal("reinstalled", got, err)
	}
	f.stage[0] = 0xff
	if _, err := f.run(Progress{}, false); !errors.Is(err, ErrActivation) || f.writes != 46 {
		t.Fatal("damaged active stage")
	}
}
func TestActivationGuards(t *testing.T) {
	for _, change := range []func(*fixture){
		func(f *fixture) { f.version = 0 },
		func(f *fixture) { f.stage[10] = 0 },
		func(f *fixture) { f.mount[2] = 0 },
	} {
		f := newFixture()
		change(f)
		if _, err := f.run(Progress{}, false); !errors.Is(err, ErrActivation) || f.writes != 0 {
			t.Fatal("unsafe preflight", err)
		}
	}
	f := newFixture()
	if _, err := f.run(Progress{}, true); err != nil || f.writes != 0 {
		t.Fatal("status should only read")
	}
	for _, fail := range []bool{false, true} {
		f := newFixture()
		if fail {
			f.failAt = 6
		} else {
			f.ignoreAt = 6
		}
		if got, err := f.run(Progress{}, false); !errors.Is(err, io.ErrUnexpectedEOF) || got.State != Interrupted {
			t.Fatal(got, err)
		}
	}
}

// The header may arrive alone, coalesced with data or followed by packet
// padding. Every WinUSB input request must be an endpoint packet multiple.
type packetFixture struct {
	*fixture
	packet           int
	split, truncated bool
}

func (f *packetFixture) packetSize() int { return f.packet }
func (f *packetFixture) receive(b []byte, _ int) (int, error) {
	if len(b)%f.packet != 0 {
		return 0, ErrInvalid
	}
	if f.split && (len(f.reply) == 1031 || len(f.reply) == 17) {
		b = b[:1]
	}
	if f.truncated && len(f.reply) <= 1030 {
		return 0, nil
	}
	n := copy(b, f.reply)
	f.reply = f.reply[n:]
	if !f.split && len(f.reply) == 0 {
		return len(b), nil
	}
	return n, nil
}
func TestPacketBoundaries(t *testing.T) {
	for _, size := range []int{64, 512, 1024} {
		for _, split := range []bool{true, false} {
			f := &packetFixture{newFixture(), size, split, false}
			result, err := runSession(f, Progress{}, true, func(time.Duration) {}, nil)
			// Split replies (real G100D behavior: 1-byte header packet then body)
			// need a second setup(1) before every body; coalesced replies already
			// carry body bytes in the first transfer so must not re-issue setup(1).
			wantReads := 4
			if split {
				wantReads = 8
			}
			if f.reads != wantReads {
				t.Fatalf("packet=%d split=%t: %d IN setups, want %d", size, split, f.reads, wantReads)
			}
			if err != nil || result != (Activation{Pending, Progress{0, 44}}) || f.writes != 0 {
				t.Fatal(size, split, err, result)
			}
		}
	}
	short := &packetFixture{newFixture(), 512, true, true}
	_, err := runSession(short, Progress{}, false, func(time.Duration) {}, nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrTimeout) ||
		!strings.Contains(err.Error(), "command #1") || !strings.Contains(err.Error(), "0/1030 bytes") ||
		!strings.Contains(err.Error(), "zero_reads=4") || short.writes != 0 {
		t.Fatal(err)
	}
}

// Scripted split-packet transport verifying exact wire sequence, timeout vs
// ZLP distinction, and partial-byte preservation on timeout.
type scriptedTransport struct {
	*fixture
	packet  int
	events  []string
	onRead  func(call int, dst []byte) (int, error)
	rxCalls int
}

func (s *scriptedTransport) packetSize() int { return s.packet }
func (s *scriptedTransport) setup(index uint16) error {
	s.events = append(s.events, "setup:"+string('0'+byte(index)))
	return s.fixture.setup(index)
}
func (s *scriptedTransport) send(frame []byte) error {
	s.events = append(s.events, "send")
	return s.fixture.send(frame)
}
func (s *scriptedTransport) receive(dst []byte, ms int) (int, error) {
	if len(dst)%s.packet != 0 {
		return 0, ErrInvalid
	}
	s.rxCalls++
	s.events = append(s.events, "rx")
	if s.onRead != nil {
		return s.onRead(s.rxCalls, dst)
	}
	return s.fixture.receive(dst, ms)
}

func TestSplitWireSequenceAndTimeoutHandling(t *testing.T) {
	// 1. Real G100D split sequence: setup(0) -> send -> setup(1) -> 1B hdr -> setup(1) -> body.
	st := &scriptedTransport{fixture: newFixture(), packet: 512}
	st.onRead = func(call int, dst []byte) (int, error) {
		if call == 1 {
			return 0, ErrTimeout // transient header timeout should retry setup(1)
		}
		if call == 2 {
			dst[0] = st.reply[0]
			st.reply = st.reply[1:]
			return 1, nil
		}
		// Partial body bytes arriving alongside ErrTimeout must be preserved.
		if call == 3 {
			n := copy(dst[:512], st.reply)
			st.reply = st.reply[n:]
			return n, ErrTimeout
		}
		n := copy(dst, st.reply)
		st.reply = st.reply[n:]
		return n, nil
	}
	s := session{transport: st}
	block, err := s.block(stageBase)
	if err != nil || len(block) < 88 {
		t.Fatalf("expected block read to recover partial bytes: err=%v len=%d", err, len(block))
	}
	wantEvents := []string{"setup:0", "send", "setup:1", "rx", "setup:1", "rx", "setup:1", "rx", "rx"}
	if strings.Join(st.events, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("wire sequence = %v, want %v", st.events, wantEvents)
	}

	// 2. Repeated body timeouts must surface ErrTimeout, not io.ErrUnexpectedEOF.
	to := &scriptedTransport{fixture: newFixture(), packet: 512}
	to.onRead = func(call int, dst []byte) (int, error) {
		if call == 1 {
			dst[0] = to.reply[0]
			to.reply = to.reply[1:]
			return 1, nil
		}
		return 0, ErrTimeout
	}
	s2 := session{transport: to}
	_, err = s2.block(stageBase)
	if !errors.Is(err, ErrTimeout) || errors.Is(err, io.ErrUnexpectedEOF) ||
		!strings.Contains(err.Error(), "timeouts=4") || !strings.Contains(err.Error(), "header=1") {
		t.Fatalf("expected ErrTimeout with diagnostics, got: %v", err)
	}
}

func TestReadTrialPacingAndTrace(t *testing.T) {
	f := &packetFixture{newFixture(), 512, true, false}
	var stagePauses, cmdPauses int
	var lines []string
	result, err := runReadTrial(f, func(d time.Duration) {
		switch d {
		case stageDelay:
			stagePauses++
		case writeDelay:
			cmdPauses++
		}
	}, ReadTrialOptions{
		Delay:         writeDelay,
		StageDelay:    stageDelay,
		PacePreflight: true,
		Log:           func(line string) { lines = append(lines, line) },
	})
	if err != nil || result.Completed != 52 || result.Controls != 156 {
		t.Fatalf("unexpected trial result: %+v err=%v", result, err)
	}
	if stagePauses != 104 || cmdPauses != 52 {
		t.Fatalf("expected 104 stage pauses and 52 inter-command pauses, got stage=%d cmd=%d", stagePauses, cmdPauses)
	}
	if len(lines) != 52 || !strings.Contains(lines[0], "op=5c cls=01 hdr=1 body=1030/1030") {
		t.Fatalf("unexpected trace lines: count=%d first=%q", len(lines), lines[0])
	}
}

func TestSessionAppliesStageAndPreflightPacing(t *testing.T) {
	f := &packetFixture{newFixture(), 512, true, false}
	var stagePauses, cmdPauses int
	got, err := runSession(f, Progress{}, true, func(d time.Duration) {
		switch d {
		case stageDelay:
			stagePauses++
		case writeDelay:
			cmdPauses++
		}
	}, nil)
	if err != nil || got != (Activation{Pending, Progress{0, 44}}) {
		t.Fatalf("unexpected inspect result: %+v err=%v", got, err)
	}
	// 4 preflight commands, each split (2 stage pauses) + 1 inter-command pause.
	if stagePauses != 8 || cmdPauses != 4 {
		t.Fatalf("expected stage=8 cmd=4 pauses, got stage=%d cmd=%d", stagePauses, cmdPauses)
	}
}

// Drop the reply after the device has already processed the request.
type missingReply struct {
	*fixture
	at int
}

func (f *missingReply) receive(dst []byte, ms int) (int, error) {
	if f.commands == f.at {
		return 0, io.ErrUnexpectedEOF
	}
	return f.fixture.receive(dst, ms)
}

func TestReadTrial(t *testing.T) {
	for _, stop := range []int{1, 38, 52, 0} {
		f := &missingReply{newFixture(), stop}
		result, err := runReadTrial(f, func(time.Duration) {}, DefaultReadTrialOptions())
		if f.writes != 0 || result.Target != 52 || result.Controls != f.commands+f.reads {
			t.Fatal(result, f.writes)
		}
		if stop == 0 {
			if err != nil || result.Completed != 52 || f.commands != 52 {
				t.Fatal(result, err)
			}
		} else if !errors.Is(err, io.ErrUnexpectedEOF) || result.Completed != stop-1 || f.commands != stop {
			t.Fatal(stop, result, err)
		}
	}
}

func TestLostReplyAndResume(t *testing.T) {
	for _, lostAt := range []int{5, 4 + stageWords/2, 48, 49} {
		f := newFixture()
		interrupted, err := runSession(&missingReply{f, lostAt}, Progress{}, false, func(time.Duration) {}, nil)
		done := min(lostAt-4, 44)
		if interrupted.State != Interrupted || !errors.Is(err, io.ErrUnexpectedEOF) || f.writes != done {
			t.Fatal(lostAt, interrupted, err, f.writes)
		}
		// A delivered write may lose its reply. Re-read, then resume with the
		// actual progress and never write any completed word a second time.
		f.commands = 0
		status, err := f.run(Progress{}, true)
		if err != nil || status.State != Pending || status.Progress != (Progress{done, 44}) {
			t.Fatal(status, err)
		}
		if _, err = f.run(Progress{done - 1, 44}, false); !errors.Is(err, ErrActivation) || f.writes != done {
			t.Fatal("resume mismatch")
		}
		f.commands = 0
		progress := done
		last, err := runSession(f, Progress{}, false, func(time.Duration) {}, func(p Progress) {
			progress++
			if p != (Progress{progress, 44}) {
				t.Fatal("wrong resumed progress", p)
			}
		})
		if err != nil || last.State != Installed || f.writes != 46 || progress != 44 {
			t.Fatal(lostAt, last, err, f.writes, progress)
		}
	}
}
