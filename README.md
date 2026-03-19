# Bad IP List

> **Disclaimer:** This repository does **not** provide proxy access of any kind. It collects IP addresses from publicly available proxy lists strictly for research, threat intelligence, and network security purposes. No proxy services are offered, endorsed, or facilitated.

## What It Does

A Go program that scrapes IP addresses from multiple open proxy sources, merges them, removes duplicates, and outputs a single `badiplist.txt` file containing only unique IPs (no ports, no protocols).

The list is published daily as a GitHub Release.

## How It Works

1. Fetches all sources concurrently.
2. Strips protocol prefixes (`http://`, `socks5://`, etc.) and port numbers from each line.
3. Validates each result with Go's `net.ParseIP` and discards anything invalid.
4. Deduplicates and sorts the IPs.
5. Writes the final list to `badiplist.txt`.

If a source is unreachable, it is skipped with a warning. The program continues as long as at least one source returns results.

## Usage

```
go build -o badiplist .
./badiplist
```

The output file `badiplist.txt` will be created in the current directory.

## Automation

A GitHub Actions workflow runs daily at 01:00 UTC. It builds the program, runs it, and publishes `badiplist.txt` as a GitHub Release. Only the two most recent releases are kept.

The workflow can also be triggered manually via `workflow_dispatch`.

## License

This project is provided as-is for research purposes.
