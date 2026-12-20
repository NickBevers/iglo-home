package lgtv

import (
	"crypto/aes"
	"crypto/cipher"
	"io"
	"net"
	"testing"
)

func TestBrightnessCommand(t *testing.T) {
	b, err := NewBrightness("10.77.42.26", "DEMO1234")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	b.address = listener.Addr().String()

	command := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var packet [3 * aes.BlockSize]byte
		if _, err := io.ReadFull(conn, packet[:]); err != nil {
			return
		}
		var iv [aes.BlockSize]byte
		b.block.Decrypt(iv[:], packet[:aes.BlockSize])
		data := packet[aes.BlockSize:]
		cipher.NewCBCDecrypter(b.block, iv[:]).CryptBlocks(data, data)
		command <- string(data[:len(data)-int(data[len(data)-1])])

		var reply [2 * aes.BlockSize]byte
		b.block.Encrypt(reply[:aes.BlockSize], iv[:])
		data = reply[aes.BlockSize:]
		copy(data, "OK\n")
		for i := 3; i < len(data); i++ {
			data[i] = aes.BlockSize - 3
		}
		cipher.NewCBCEncrypter(b.block, iv[:]).CryptBlocks(data, data)
		_, _ = conn.Write(reply[:aes.BlockSize])
		_, _ = conn.Write(reply[aes.BlockSize:])
	}()

	if err := b.Set(t.Context(), 20); err != nil {
		t.Fatal(err)
	}
	if got := <-command; got != "PICTURE_BACKLIGHT 20\r" {
		t.Fatalf("unexpected command %q", got)
	}
}
