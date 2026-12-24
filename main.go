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

// scripts/package-release.sh sets this to the release tag at link time.
var version = "dev"

const usage = `📅 koyomi — Your week in Google Calendar

Usage
  kym [--timezone Asia/Tokyo]   Show each account's primary calendar
  kym --version                 Show the installed version
  kym auth google               Add or reconnect a Google account
  kym auth list                 List saved calendar providers and accounts
  kym auth remove <email>       Remove one local Google sign-in

🔑 First sign-in
  Set KOYOMI_GOOGLE_CREDENTIALS to the path of your Google desktop
  OAuth client JSON file, then run 'kym auth google'.
  Repeat for each account you want to display.
`

func runAuth(args []string, in io.Reader, out io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "google":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return google.Authenticate(ctx, in, out)
	case len(args) == 1 && args[0] == "list":
		return google.ListAccounts(out)
	case len(args) == 2 && args[0] == "remove":
		if err := google.RemoveAccount(args[1]); err != nil {
			return err
		}
		fmt.Fprintln(out, "Removed the local Google sign-in. Restart any open kym windows.")
		return nil
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Fprint(out, usage)
		return nil
	default:
		return errors.New("Usage: kym auth google | list | remove <email>")
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) > 0 && args[0] == "auth" {
		return runAuth(args[1:], in, out)
	}

	flags := flag.NewFlagSet("kym", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	zone := flags.String("timezone", "Asia/Tokyo", "IANA time zone")
	showVersion := flags.Bool("version", false, "Show the installed version")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, usage)
			return nil
		}
		return fmt.Errorf("%w. Run 'kym --help' for usage.", err)
	}
	if flags.NArg() != 0 {
		return errors.New("Unexpected argument. Run 'kym --help' for usage.")
	}
	if *showVersion {
		fmt.Fprintln(out, "kym", version)
		return nil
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
	accounts, err := google.Open(ctx)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(tui.NewWithAccounts(ctx, accounts, time.Now().In(loc))).Run()
	return err
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "❌ kym —", err)
		os.Exit(1)
	}
}
