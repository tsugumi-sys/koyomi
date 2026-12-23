package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tsugumi-sys/koyomi/internal/google"
	"github.com/tsugumi-sys/koyomi/internal/tui"
)

const usage = `📅 koyomi — Your week in Google Calendar

Usage
  koyomi [--timezone Asia/Tokyo]   Open the calendar
  koyomi auth google               Sign in with Google

🔑 First sign-in
  Set KOYOMI_GOOGLE_CREDENTIALS to the path of your Google desktop
  OAuth client JSON file, then run 'koyomi auth google'.
`

func run(args []string) error {
	if len(args) > 0 && args[0] == "auth" {
		if len(args) != 2 || args[1] != "google" {
			return errors.New("Run 'koyomi auth google' to sign in.")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		if err := google.Authenticate(ctx, os.Stdout); err != nil {
			return err
		}
		fmt.Println("✅ Signed in with Google. Run 'koyomi' to open your calendar.")
		return nil
	}

	flags := flag.NewFlagSet("koyomi", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	zone := flags.String("timezone", "Asia/Tokyo", "IANA time zone")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(usage)
			return nil
		}
		return fmt.Errorf("%w. Run 'koyomi --help' for usage.", err)
	}
	if flags.NArg() != 0 {
		return errors.New("Unexpected argument. Run 'koyomi --help' for usage.")
	}
	if *zone == "JST" {
		*zone = "Asia/Tokyo"
	}
	loc, err := time.LoadLocation(*zone)
	if err != nil || *zone == "" || *zone == "Local" {
		return fmt.Errorf("Unknown time zone %q. Use an IANA name such as Asia/Tokyo.", *zone)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider, err := google.Open(ctx)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(tui.New(ctx, provider, time.Now().In(loc))).Run()
	return err
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "❌ koyomi —", err)
		os.Exit(1)
	}
}
