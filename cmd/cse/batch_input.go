package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

func printDirectReport(out io.Writer, report any, counts map[string]int) int {
	fmt.Fprintln(out, mustJSON(report))
	if counts["held"] > 0 || counts["uncertain"] > 0 || counts["not_started"] > 0 {
		return 3
	}
	return 0
}

func readBatchInput(args []string, stdin io.Reader, dest any) (bool, error) {
	flags := flag.NewFlagSet("batch input", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("input", "", "JSON input path or - for stdin")
	preview := flags.Bool("preview", false, "preview without writing")
	if err := flags.Parse(args); err != nil {
		return false, err
	}

	if *path == "" || flags.NArg() != 0 {
		return false, errors.New("expected --input PATH|- and optional --preview")
	}
	var source io.Reader = stdin
	if *path != "-" {
		f, err := os.Open(*path)
		if err != nil {
			return false, fmt.Errorf("open input: %w", err)
		}
		defer f.Close()
		source = f
	}
	decoder := json.NewDecoder(source)
	if err := decoder.Decode(dest); err != nil {
		return false, fmt.Errorf("decode input: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return false, errors.New("input must contain one JSON document")
		}
		return false, fmt.Errorf("decode input: %w", err)
	}
	return *preview, nil
}
