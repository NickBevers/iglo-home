// Command cectest prints HDMI CEC traffic and decoded TV remote actions.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/NickBevers/iglo-home/internal/input"
)

func main() {
	device := flag.String("device", "/dev/cec0", "CEC device to open")
	active := flag.Bool("active", false, "announce the Pi as the active HDMI source")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("Waiting for CEC on %s. Press remote buttons. Ctrl+C exits.\n", *device)
	cfg := input.LinuxConfig{
		CECDevice:    *device,
		DisableEvdev: true,
		AnnounceCEC:  *active,
		OnError:      func(err error) { log.Print(err) },
		OnCECState:   printState,
		OnCECFrame:   printFrame,
	}
	if err := input.RunLinux(ctx, cfg, nil); err != nil {
		log.Fatal(err)
	}
}

func printState(state input.CECState) {
	addr := state.PhysicalAddress
	if addr == 0xffff {
		fmt.Println("CEC physical address unavailable. Check HDMI and Simplink on the TV.")
		return
	}
	fmt.Printf("Physical address %x.%x.%x.%x. Logical address mask %#04x.\n",
		addr>>12, (addr>>8)&15, (addr>>4)&15, addr&15, state.LogicalMask)
}

func printFrame(frame input.CECFrame) {
	header := frame.Bytes[0]
	fmt.Printf("%x to %x  % x", header>>4, header&15, frame.Bytes)
	if frame.Action.Kind != "" {
		fmt.Printf("  %s", frame.Action.Kind)
	}
	fmt.Println()
}
