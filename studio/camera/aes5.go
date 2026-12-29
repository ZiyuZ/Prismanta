package camera

import (
	"encoding/binary"
	"errors"
)

// Pure-Go implementation of the 5-round AES-128 CBC cipher used by Panasonic
// MC3231 UPD containers. Matches standard AES-128 primitives (S-box, MixColumns,
// key schedule) restricted to `rounds` rounds (5 for MC3231, 10 for standard AES).

var (
	aesSBox    [256]byte
	aesInvSBox [256]byte
	aesTE0     [256]uint32
	aesTE1     [256]uint32
	aesTE2     [256]uint32
	aesTE3     [256]uint32
	aesTD0     [256]uint32
	aesTD1     [256]uint32
	aesTD2     [256]uint32
	aesTD3     [256]uint32
)

func gfMul(a, b byte) byte {
	var r byte
	for range 8 {
		if b&1 != 0 {
			r ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1B
		}
		b >>= 1
	}
	return r
}

func rotl8(v byte, c uint) byte {
	return (v << c) | (v >> (8 - c))
}

func rotr32(w uint32, n uint) uint32 {
	return (w >> n) | (w << (32 - n))
}

func pack32(a, b, c, d byte) uint32 {
	return uint32(a)<<24 | uint32(b)<<16 | uint32(c)<<8 | uint32(d)
}

func init() {
	for v := range 256 {
		var rec byte
		if v != 0 {
			rec = 1
			for range 254 {
				rec = gfMul(rec, byte(v))
			}
		}
		mapped := rec ^ rotl8(rec, 1) ^ rotl8(rec, 2) ^ rotl8(rec, 3) ^ rotl8(rec, 4) ^ 0x63
		aesSBox[v] = mapped
		aesInvSBox[mapped] = byte(v)
	}
	for x := range 256 {
		s := aesSBox[x]
		t := pack32(gfMul(s, 2), s, s, gfMul(s, 3))
		aesTE0[x] = t
		aesTE1[x] = rotr32(t, 8)
		aesTE2[x] = rotr32(t, 16)
		aesTE3[x] = rotr32(t, 24)

		inv := aesInvSBox[x]
		d := pack32(gfMul(inv, 14), gfMul(inv, 9), gfMul(inv, 13), gfMul(inv, 11))
		aesTD0[x] = d
		aesTD1[x] = rotr32(d, 8)
		aesTD2[x] = rotr32(d, 16)
		aesTD3[x] = rotr32(d, 24)
	}
}

func aesExpandKey(key []byte, rounds int) []uint32 {
	sched := make([]byte, 16*(rounds+1))
	copy(sched, key[:16])
	rcon := byte(1)
	for pos := 16; pos < len(sched); pos += 4 {
		var tmp [4]byte
		copy(tmp[:], sched[pos-4:pos])
		if pos%16 == 0 {
			tmp = [4]byte{aesSBox[tmp[1]] ^ rcon, aesSBox[tmp[2]], aesSBox[tmp[3]], aesSBox[tmp[0]]}
			rcon = gfMul(rcon, 2)
		}
		for i := range 4 {
			sched[pos+i] = sched[pos-16+i] ^ tmp[i]
		}
	}
	words := make([]uint32, 4*(rounds+1))
	for i := range words {
		words[i] = binary.BigEndian.Uint32(sched[i*4:])
	}
	return words
}

func invMixWord(w uint32) uint32 {
	b := [4]byte{byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w)}
	return pack32(
		gfMul(b[0], 14)^gfMul(b[1], 11)^gfMul(b[2], 13)^gfMul(b[3], 9),
		gfMul(b[1], 14)^gfMul(b[2], 11)^gfMul(b[3], 13)^gfMul(b[0], 9),
		gfMul(b[2], 14)^gfMul(b[3], 11)^gfMul(b[0], 13)^gfMul(b[1], 9),
		gfMul(b[3], 14)^gfMul(b[0], 11)^gfMul(b[1], 13)^gfMul(b[2], 9),
	)
}

func aesCBC(data, key, iv []byte, encrypt bool, rounds int) ([]byte, error) {
	if len(key) != 16 || len(iv) != 16 || len(data)%16 != 0 || rounds < 1 {
		return nil, errors.New("invalid aes-cbc parameters")
	}
	ek := aesExpandKey(key, rounds)
	out := make([]byte, len(data))
	if encrypt {
		p0 := binary.BigEndian.Uint32(iv[0:4])
		p1 := binary.BigEndian.Uint32(iv[4:8])
		p2 := binary.BigEndian.Uint32(iv[8:12])
		p3 := binary.BigEndian.Uint32(iv[12:16])
		for off := 0; off < len(data); off += 16 {
			s0 := binary.BigEndian.Uint32(data[off:off+4]) ^ p0 ^ ek[0]
			s1 := binary.BigEndian.Uint32(data[off+4:off+8]) ^ p1 ^ ek[1]
			s2 := binary.BigEndian.Uint32(data[off+8:off+12]) ^ p2 ^ ek[2]
			s3 := binary.BigEndian.Uint32(data[off+12:off+16]) ^ p3 ^ ek[3]
			k := 4
			for range rounds - 1 {
				t0 := aesTE0[s0>>24] ^ aesTE1[(s1>>16)&255] ^ aesTE2[(s2>>8)&255] ^ aesTE3[s3&255] ^ ek[k]
				t1 := aesTE0[s1>>24] ^ aesTE1[(s2>>16)&255] ^ aesTE2[(s3>>8)&255] ^ aesTE3[s0&255] ^ ek[k+1]
				t2 := aesTE0[s2>>24] ^ aesTE1[(s3>>16)&255] ^ aesTE2[(s0>>8)&255] ^ aesTE3[s1&255] ^ ek[k+2]
				t3 := aesTE0[s3>>24] ^ aesTE1[(s0>>16)&255] ^ aesTE2[(s1>>8)&255] ^ aesTE3[s2&255] ^ ek[k+3]
				s0, s1, s2, s3 = t0, t1, t2, t3
				k += 4
			}
			p0 = (uint32(aesSBox[s0>>24])<<24 | uint32(aesSBox[(s1>>16)&255])<<16 | uint32(aesSBox[(s2>>8)&255])<<8 | uint32(aesSBox[s3&255])) ^ ek[k]
			p1 = (uint32(aesSBox[s1>>24])<<24 | uint32(aesSBox[(s2>>16)&255])<<16 | uint32(aesSBox[(s3>>8)&255])<<8 | uint32(aesSBox[s0&255])) ^ ek[k+1]
			p2 = (uint32(aesSBox[s2>>24])<<24 | uint32(aesSBox[(s3>>16)&255])<<16 | uint32(aesSBox[(s0>>8)&255])<<8 | uint32(aesSBox[s1&255])) ^ ek[k+2]
			p3 = (uint32(aesSBox[s3>>24])<<24 | uint32(aesSBox[(s0>>16)&255])<<16 | uint32(aesSBox[(s1>>8)&255])<<8 | uint32(aesSBox[s2&255])) ^ ek[k+3]
			binary.BigEndian.PutUint32(out[off:off+4], p0)
			binary.BigEndian.PutUint32(out[off+4:off+8], p1)
			binary.BigEndian.PutUint32(out[off+8:off+12], p2)
			binary.BigEndian.PutUint32(out[off+12:off+16], p3)
		}
		return out, nil
	}

	dk := make([]uint32, 0, len(ek))
	dk = append(dk, ek[4*rounds:4*rounds+4]...)
	for r := rounds - 1; r >= 1; r-- {
		for j := range 4 {
			dk = append(dk, invMixWord(ek[4*r+j]))
		}
	}
	dk = append(dk, ek[0:4]...)

	c0p := binary.BigEndian.Uint32(iv[0:4])
	c1p := binary.BigEndian.Uint32(iv[4:8])
	c2p := binary.BigEndian.Uint32(iv[8:12])
	c3p := binary.BigEndian.Uint32(iv[12:16])
	for off := 0; off < len(data); off += 16 {
		c0 := binary.BigEndian.Uint32(data[off : off+4])
		c1 := binary.BigEndian.Uint32(data[off+4 : off+8])
		c2 := binary.BigEndian.Uint32(data[off+8 : off+12])
		c3 := binary.BigEndian.Uint32(data[off+12 : off+16])
		s0, s1, s2, s3 := c0^dk[0], c1^dk[1], c2^dk[2], c3^dk[3]
		k := 4
		for range rounds - 1 {
			t0 := aesTD0[s0>>24] ^ aesTD1[(s3>>16)&255] ^ aesTD2[(s2>>8)&255] ^ aesTD3[s1&255] ^ dk[k]
			t1 := aesTD0[s1>>24] ^ aesTD1[(s0>>16)&255] ^ aesTD2[(s3>>8)&255] ^ aesTD3[s2&255] ^ dk[k+1]
			t2 := aesTD0[s2>>24] ^ aesTD1[(s1>>16)&255] ^ aesTD2[(s0>>8)&255] ^ aesTD3[s3&255] ^ dk[k+2]
			t3 := aesTD0[s3>>24] ^ aesTD1[(s2>>16)&255] ^ aesTD2[(s1>>8)&255] ^ aesTD3[s0&255] ^ dk[k+3]
			s0, s1, s2, s3 = t0, t1, t2, t3
			k += 4
		}
		d0 := (uint32(aesInvSBox[s0>>24])<<24 | uint32(aesInvSBox[(s3>>16)&255])<<16 | uint32(aesInvSBox[(s2>>8)&255])<<8 | uint32(aesInvSBox[s1&255])) ^ dk[k]
		d1 := (uint32(aesInvSBox[s1>>24])<<24 | uint32(aesInvSBox[(s0>>16)&255])<<16 | uint32(aesInvSBox[(s3>>8)&255])<<8 | uint32(aesInvSBox[s2&255])) ^ dk[k+1]
		d2 := (uint32(aesInvSBox[s2>>24])<<24 | uint32(aesInvSBox[(s1>>16)&255])<<16 | uint32(aesInvSBox[(s0>>8)&255])<<8 | uint32(aesInvSBox[s3&255])) ^ dk[k+2]
		d3 := (uint32(aesInvSBox[s3>>24])<<24 | uint32(aesInvSBox[(s2>>16)&255])<<16 | uint32(aesInvSBox[(s1>>8)&255])<<8 | uint32(aesInvSBox[s0&255])) ^ dk[k+3]
		binary.BigEndian.PutUint32(out[off:off+4], d0^c0p)
		binary.BigEndian.PutUint32(out[off+4:off+8], d1^c1p)
		binary.BigEndian.PutUint32(out[off+8:off+12], d2^c2p)
		binary.BigEndian.PutUint32(out[off+12:off+16], d3^c3p)
		c0p, c1p, c2p, c3p = c0, c1, c2, c3
	}
	return out, nil
}
