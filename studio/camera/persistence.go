package camera

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"time"
)

const (
	keyWords      = 32
	loaderHdrSize = 32
	loaderMagic   = 0x4C4D5250 // 'PRML'
	// Thumb-2 BL 0x04C4CB16 -> 0x0533F0A0 (Prismanta Loader v1 entry)
	persistentHookWord = 0xF2C3F2F2 // little-endian halfwords: 0xF2F2, 0xF2C3
)

var (
	panasonicPublicKey = mustDecodeHex(
		"5adc5581e104951f2ab558ee6781be92328021c160742b6c06cf3e71fdfafbe9" +
			"fa0319cedb15aba6116f8d817f0e9666f50a4a81fadddfce727f7fc58d6014cc",
	)
	prismantaPublicKey = mustDecodeHex(
		"d84285942d0937ce8ca6be013d1409640c86dde109727f42112e3316206b2e2e" +
			"3e6692253ea46aba30aa1c45d8d067ed09c046fc5679be6554a34d716645cc0f",
	)
)

func mustDecodeHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 64 {
		panic("invalid public key hex")
	}
	return b
}

type BodyInstallKind string

const (
	BodyUnknown    BodyInstallKind = "unknown"
	BodyStock      BodyInstallKind = "stock"
	BodyRAMTrial   BodyInstallKind = "ram_trial"
	BodyKeyOnly    BodyInstallKind = "key_only"
	BodyPersistent BodyInstallKind = "persistent"
	BodyForeign    BodyInstallKind = "foreign"
)

type BodyState struct {
	Kind          BodyInstallKind
	StockVersion  uint16
	LoaderVersion uint16
	LoaderFlags   uint16
	LoaderCalls   uint32
	LoaderStatus  uint32
	KeyState      string // "stock", "prismanta", "partial", "foreign"
	HookState     string // "stock", "ram_trial", "persistent", "foreign"
}

func classifyKey(cur []byte) (todo []int, state string, err error) {
	if len(cur) < 64 {
		return nil, "foreign", ErrActivation
	}
	if bytes.Equal(cur[:64], panasonicPublicKey) {
		todo = make([]int, keyWords)
		for i := range keyWords {
			todo[i] = i
		}
		return todo, "stock", nil
	}
	if bytes.Equal(cur[:64], prismantaPublicKey) {
		return nil, "prismanta", nil
	}
	for i := range keyWords {
		got := le.Uint16(cur[i*2:])
		stock := le.Uint16(panasonicPublicKey[i*2:])
		want := le.Uint16(prismantaPublicKey[i*2:])
		if got != stock && got != want {
			return nil, "foreign", ErrActivation
		}
		if got != want {
			todo = append(todo, i)
		}
	}
	return todo, "partial", nil
}

func (s *session) writeKeySlot(i int) error {
	if i < 0 || i >= keyWords {
		return ErrActivation
	}
	frame := make([]byte, 16)
	frame[0], frame[3] = 8, 0x9c
	le.PutUint32(frame[4:], uint32(keyBase+2*i))
	le.PutUint16(frame[8:], le.Uint16(prismantaPublicKey[2*i:]))
	_, err := s.exchange(frame)
	return err
}

func runInspectBody(device transport, pause func(time.Duration)) (BodyState, error) {
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	for _, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		if err := s.checkAnchor(anchor); err != nil {
			return BodyState{Kind: BodyUnknown}, err
		}
		pause(writeDelay)
	}
	keyBlk, err := s.block(keyBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}
	pause(writeDelay)
	mountBlk, err := s.block(mountBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}
	pause(writeDelay)
	ldrBlk, err := s.block(loaderBase)
	if err != nil {
		return BodyState{Kind: BodyUnknown}, err
	}

	st := BodyState{StockVersion: 0x0150}
	_, st.KeyState, _ = classifyKey(keyBlk)

	hookWord := le.Uint32(mountBlk[:4])
	ramHookWord := uint32(installation[stageWords]) | uint32(installation[stageWords+1])<<16
	switch hookWord {
	case 0xf9edf7ff:
		st.HookState = "stock"
	case ramHookWord:
		st.HookState = "ram_trial"
	case persistentHookWord:
		st.HookState = "persistent"
	default:
		st.HookState = fmt.Sprintf("foreign(0x%08x)", hookWord)
	}

	if len(ldrBlk) >= loaderHdrSize && le.Uint32(ldrBlk[:4]) == loaderMagic {
		st.LoaderVersion = le.Uint16(ldrBlk[4:6])
		st.LoaderFlags = le.Uint16(ldrBlk[6:8])
		st.LoaderCalls = le.Uint32(ldrBlk[12:16])
		st.LoaderStatus = le.Uint32(ldrBlk[16:20])
	}

	switch {
	case st.KeyState == "prismanta" && st.HookState == "persistent" && st.LoaderVersion > 0:
		st.Kind = BodyPersistent
	case st.KeyState == "prismanta" && st.HookState == "stock":
		st.Kind = BodyKeyOnly
	case st.KeyState == "stock" && st.HookState == "ram_trial":
		st.Kind = BodyRAMTrial
	case st.KeyState == "stock" && st.HookState == "stock":
		st.Kind = BodyStock
	default:
		st.Kind = BodyForeign
	}
	return st, nil
}

func runStagePublicKey(device transport, pause func(time.Duration), report func(Progress)) (Activation, error) {
	s := session{transport: device, stageDelay: stageDelay, pause: pause}
	for _, anchor := range []uint32{0x04b181e2, 0x04b60000} {
		if err := s.checkAnchor(anchor); err != nil {
			return Activation{}, err
		}
		pause(writeDelay)
	}
	keyBlk, err := s.block(keyBase)
	if err != nil {
		return Activation{}, err
	}
	todo, _, err := classifyKey(keyBlk)
	if err != nil {
		return Activation{}, err
	}
	if len(todo) == 0 {
		return Activation{State: Installed, Progress: Progress{keyWords, keyWords}}, nil
	}
	done := keyWords - len(todo)
	pause(writeDelay)
	for j, idx := range todo {
		if err = s.writeKeySlot(idx); err != nil {
			return Activation{State: Interrupted}, fmt.Errorf("key word %d/%d: %w", idx+1, keyWords, err)
		}
		if report != nil {
			report(Progress{done + j + 1, keyWords})
		}
		pause(writeDelay)
	}
	keyBlk, err = s.block(keyBase)
	if err != nil {
		return Activation{State: Interrupted}, err
	}
	left, _, err := classifyKey(keyBlk)
	if err != nil {
		return Activation{}, err
	}
	if len(left) != 0 {
		return Activation{State: Interrupted}, fmt.Errorf("verified %d/%d key words: %w", keyWords-len(left), keyWords, io.ErrUnexpectedEOF)
	}
	return Activation{State: Installed, Progress: Progress{keyWords, keyWords}}, nil
}
