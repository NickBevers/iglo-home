// Package lgtv controls the OLED panel through LG Network IP Control.
package lgtv

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

const exchangeTimeout = 2 * time.Second

type Brightness struct {
	address string
	block   cipher.Block
}

func NewBrightness(ip, passcode string) (*Brightness, error) {
	address, err := netip.ParseAddr(ip)
	if err != nil || !address.IsPrivate() {
		return nil, errors.New("LG IP Control requires a private IP address")
	}
	if len(passcode) != 8 || strings.ContainsFunc(passcode, func(c rune) bool {
		return !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z')
	}) {
		return nil, errors.New("LG IP Control requires an eight-character keycode")
	}
	// LG IP Control guide sections 4 and 7, verified on the LG C5 on 2026-12-20.
	salt := []byte{0x63, 0x61, 0xb8, 0x0e, 0x9b, 0xdc, 0xa6, 0x63, 0x8d, 0x07, 0x20, 0xf2, 0xcc, 0x56, 0x8f, 0xb9}
	key, err := pbkdf2.Key(sha256.New, passcode, salt, 16384, aes.BlockSize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return &Brightness{address: net.JoinHostPort(address.String(), "9761"), block: block}, nil
}

func (b *Brightness) Set(ctx context.Context, level int) error {
	if level < 0 || level > 100 {
		return errors.New("LG brightness must be between 0 and 100")
	}
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", b.address)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	// All valid PICTURE_BACKLIGHT commands take two payload blocks.
	packet := make([]byte, 3*aes.BlockSize)
	var iv [aes.BlockSize]byte
	rand.Read(iv[:])
	b.block.Encrypt(packet[:aes.BlockSize], iv[:])
	payload := packet[aes.BlockSize:]
	n := copy(payload, fmt.Sprintf("PICTURE_BACKLIGHT %d\r", level))
	for i := n; i < len(payload); i++ {
		payload[i] = byte(len(payload) - n)
	}
	cipher.NewCBCEncrypter(b.block, iv[:]).CryptBlocks(payload, payload)
	if _, err := conn.Write(packet); err != nil {
		return err
	}

	var reply [2 * aes.BlockSize]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return err
	}
	b.block.Decrypt(iv[:], reply[:aes.BlockSize])
	payload = reply[aes.BlockSize:]
	cipher.NewCBCDecrypter(b.block, iv[:]).CryptBlocks(payload, payload)
	if string(payload[:3]) != "OK\n" {
		return errors.New("LG did not acknowledge the brightness change")
	}
	for _, pad := range payload[3:] {
		if pad != aes.BlockSize-3 {
			return errors.New("LG returned an invalid brightness acknowledgement")
		}
	}
	return nil
}
