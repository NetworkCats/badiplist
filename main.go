package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

var sources = []string{
	"https://sockslist.us/Raw",
	"https://api.proxyscrape.com/v4/free-proxy-list/get?request=display_proxies&format=text",
	"https://raw.githubusercontent.com/proxifly/free-proxy-list/refs/heads/main/proxies/all/data.txt",
	"https://raw.githubusercontent.com/roosterkid/openproxylist/refs/heads/main/HTTPS_RAW.txt",
	"https://raw.githubusercontent.com/iplocate/free-proxy-list/refs/heads/main/all-proxies.txt",
	"https://raw.githubusercontent.com/TheSpeedX/PROXY-List/master/socks5.txt",
	"https://raw.githubusercontent.com/TheSpeedX/PROXY-List/master/socks4.txt",
	"https://raw.githubusercontent.com/TheSpeedX/PROXY-List/master/http.txt",
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[badiplist] ")

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		ips = make(map[string]struct{})
	)

	client := &http.Client{
		Timeout: 60 * time.Second,
	}

	for _, src := range sources {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()

			found, err := fetch(client, url)
			if err != nil {
				log.Printf("WARN: failed to fetch %s: %v", url, err)
				return
			}

			mu.Lock()
			for _, ip := range found {
				ips[ip] = struct{}{}
			}
			mu.Unlock()

			log.Printf("OK: %s -> %d IPs", url, len(found))
		}(src)
	}

	// Fetch VPNGate server list (CSV format, needs dedicated parser).
	wg.Add(1)
	go func() {
		defer wg.Done()

		vpnGateURL := "https://www.vpngate.net/api/iphone/"
		found, err := fetchVPNGate(client, vpnGateURL)
		if err != nil {
			log.Printf("WARN: failed to fetch %s: %v", vpnGateURL, err)
			return
		}

		mu.Lock()
		for _, ip := range found {
			ips[ip] = struct{}{}
		}
		mu.Unlock()

		log.Printf("OK: %s -> %d IPs", vpnGateURL, len(found))
	}()

	wg.Wait()

	if len(ips) == 0 {
		log.Fatal("ERROR: no IPs collected from any source")
	}

	sorted := make([]string, 0, len(ips))
	for ip := range ips {
		sorted = append(sorted, ip)
	}
	sort.Strings(sorted)

	if err := writeFile("badiplist.txt", sorted); err != nil {
		log.Fatalf("ERROR: failed to write output: %v", err)
	}

	log.Printf("DONE: wrote %d unique IPs to badiplist.txt", len(sorted))
}

// fetch downloads a proxy list from the given URL and returns extracted IPs.
func fetch(client *http.Client, url string) ([]string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("GET: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	var ips []string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		ip := extractIP(scanner.Text())
		if ip != "" {
			ips = append(ips, ip)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}

	return ips, nil
}

// extractIP parses a single line and returns a valid IP address, or "" if none found.
// It strips protocol prefixes (http://, https://, socks4://, socks5://) and port numbers.
func extractIP(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return ""
	}

	// Strip protocol prefix.
	if idx := strings.Index(line, "://"); idx != -1 {
		line = line[idx+3:]
	}

	// Strip port suffix. For IPv6 with brackets like [::1]:port, handle that too.
	host := line
	if strings.HasPrefix(host, "[") {
		// IPv6 bracket notation: [ip]:port
		if end := strings.Index(host, "]"); end != -1 {
			host = host[1:end]
		}
	} else {
		// IPv4 or bare IPv6: split on last colon for IPv4:port
		if i := strings.LastIndex(host, ":"); i != -1 {
			candidate := host[:i]
			// Only strip if the part before colon looks like an IPv4 address
			// (to avoid stripping parts of an IPv6 address without brackets).
			if net.ParseIP(candidate) != nil {
				host = candidate
			}
		}
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}

	// Filter out unroutable/bogus addresses.
	if ip.IsUnspecified() || ip.IsLoopback() {
		return ""
	}

	return ip.String()
}

// fetchVPNGate downloads the VPNGate server list CSV and returns extracted IPs.
// The API returns CSV with the IP address in the second column (index 1).
// Lines starting with '*' or '#' are skipped.
func fetchVPNGate(client *http.Client, url string) ([]string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("GET: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	var ips []string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.SplitN(line, ",", 3)
		if len(fields) < 2 {
			continue
		}

		ip := net.ParseIP(strings.TrimSpace(fields[1]))
		if ip == nil {
			continue
		}
		if ip.IsUnspecified() || ip.IsLoopback() {
			continue
		}

		ips = append(ips, ip.String())
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}

	return ips, nil
}

// writeFile writes the list of IPs to a file, one per line.
func writeFile(path string, ips []string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, ip := range ips {
		fmt.Fprintln(w, ip)
	}
	return w.Flush()
}
