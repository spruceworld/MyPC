//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
)

var errSetupOpen = errors.New("setup is already open")

// pairInteractive asks for the code in the terminal (development builds).
func pairInteractive(paths Paths, code string) (Config, error) {
	cfg, err := serverConfig()
	if err != nil {
		return cfg, err
	}
	con := openConsole("MyPC")
	defer con.Close()
	con.Println("On your phone, open MyPC, tap Add a PC and enter the code here.")
	for attempt := 0; attempt < 5; attempt++ {
		c := code
		if c == "" || attempt > 0 {
			c = con.Prompt("Pairing code: ")
		}
		c = normalizeCode(c)
		if len(c) != 8 {
			con.Println("The code has 8 letters and numbers, like ABCD-2345.")
			continue
		}
		out, err := redeem(context.Background(), paths, cfg, c)
		if err != nil {
			con.Println(friendlyError(err))
			continue
		}
		con.Println(fmt.Sprintf("Connected as %q.", out.DeviceName))
		return out, nil
	}
	return cfg, errors.New("pairing cancelled")
}
