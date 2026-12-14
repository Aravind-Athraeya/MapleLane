package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// baseURL is Hamilton's ArcGIS Online organisation. Open data, no key.
const baseURL = "https://services.arcgis.com/rYz782eMbySr2srL/arcgis/rest/services"

// layer describes one feature layer and how to page through it.
type layer struct {
	// Slug names the files on disk.
	Slug string
	// Path is the layer's position under baseURL.
	Path string
	// OrderBy is the field paged results are sorted by.
	//
	// Not optional, and the reason is the whole correctness of the
	// download. ArcGIS implements resultOffset over whatever order the
	// underlying store happens to return, so an unordered paged read can
	// repeat one row and silently omit another; the counts still add up,
	// which is what makes it dangerous. Sorting on the object id makes the
	// pages a stable partition of the table, and makes resumption by line
	// count valid rather than merely plausible.
	OrderBy string
	// PageSize is capped per layer by the server's maxRecordCount — 2000
	// for the table, 1000 for the injury layer. Asking for more is not an
	// error, it is a silently truncated page, so these are read from the
	// layer metadata rather than assumed.
	PageSize int
	// Geometry is whether to ask for coordinates. Only the injury layer
	// has any; asking the table for geometry returns an empty object per
	// row and wastes bytes.
	Geometry bool
}

var layers = []layer{
	{
		Slug:     "hamilton_traffic_collisions",
		Path:     "Traffic_Collisions/FeatureServer/0",
		OrderBy:  "FID",
		PageSize: 2000,
		Geometry: false,
	},
	{
		Slug:     "hamilton_injury_collisions",
		Path:     "Injury_Collisions/FeatureServer/0",
		OrderBy:  "OBJECTID",
		PageSize: 1000,
		Geometry: true,
	},
}

// manifest records what was downloaded, so a later run can tell a complete
// copy from a truncated one without re-reading the whole file.
type manifest struct {
	Slug        string    `json:"slug"`
	SourceURL   string    `json:"source_url"`
	ServerCount int       `json:"server_count"`
	RowsWritten int       `json:"rows_written"`
	Complete    bool      `json:"complete"`
	FetchedAt   time.Time `json:"fetched_at"`
	PageSize    int       `json:"page_size"`
	OrderBy     string    `json:"order_by"`
	OutSR       string    `json:"out_sr,omitempty"`
	Bytes       int64     `json:"bytes"`
}

// queryResponse is the subset of an ArcGIS query reply this needs.
//
// Features are kept as raw JSON rather than decoded: the point of the
// download is to keep the server's own representation byte-for-byte, so the
// profile can discover fields and values this tool was never told about.
type queryResponse struct {
	Features      []json.RawMessage `json:"features"`
	ExceededLimit bool              `json:"exceededTransferLimit"`
	Error         *struct {
		Code    int      `json:"code"`
		Message string   `json:"message"`
		Details []string `json:"details"`
	} `json:"error"`
}

func runFetch(dir string, force bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 90 * time.Second}

	for _, l := range layers {
		if err := fetchLayer(client, l, dir, force); err != nil {
			return fmt.Errorf("%s: %w", l.Slug, err)
		}
	}
	return nil
}

func fetchLayer(client *http.Client, l layer, dir string, force bool) error {
	dataPath := filepath.Join(dir, l.Slug+".ndjson")
	manifestPath := filepath.Join(dir, l.Slug+".manifest.json")

	count, err := serverCount(client, l)
	if err != nil {
		return err
	}
	fmt.Printf("%s: server reports %d rows\n", l.Slug, count)

	// Idempotence. A complete local copy whose row count still matches the
	// server is left alone — the publisher appends to these layers a few
	// times a year, so "already downloaded" is the normal case and should
	// cost one count query, not 140,000 rows of traffic.
	if !force {
		if existing, err := readManifest(manifestPath); err == nil {
			if existing.Complete && existing.RowsWritten == count {
				if info, err := os.Stat(dataPath); err == nil && info.Size() == existing.Bytes {
					fmt.Printf("%s: local copy is complete and current, skipping\n", l.Slug)
					return nil
				}
			}
		}
	}

	// Resumption works on the partial file's line count rather than on a
	// recorded offset, because the line count is the thing that is actually
	// true after a crash mid-write. A torn final line is dropped on the way
	// in, so the resume point is always a whole number of records.
	partialPath := dataPath + ".partial"
	if force {
		_ = os.Remove(partialPath)
	}
	written, err := truncateToWholeLines(partialPath)
	if err != nil {
		return err
	}
	if written > 0 {
		fmt.Printf("%s: resuming from row %d\n", l.Slug, written)
	}

	file, err := os.OpenFile(partialPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	for written < count {
		page, err := fetchPage(client, l, written)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			// The server has stopped handing out rows before reaching the
			// count it advertised. Treat it as an error rather than a
			// clean finish: a short file that claims to be complete is
			// worse than no file.
			return fmt.Errorf("empty page at offset %d but server claims %d rows", written, count)
		}
		for _, feature := range page {
			// Compacted onto one line. ArcGIS does not pretty-print, but
			// nothing guarantees that, and newline-delimited JSON stops
			// being newline-delimited the moment a record contains one.
			line, err := compactJSON(feature)
			if err != nil {
				return err
			}
			if _, err := file.Write(append(line, '\n')); err != nil {
				return err
			}
		}
		written += len(page)
		fmt.Printf("%s: %d/%d\n", l.Slug, written, count)

		// Politeness. This is a free public endpoint paid for by the City
		// of Hamilton, and 72 requests arriving as fast as the network
		// allows is indistinguishable from a small attack.
		time.Sleep(250 * time.Millisecond)
	}

	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(partialPath, dataPath); err != nil {
		return err
	}

	info, err := os.Stat(dataPath)
	if err != nil {
		return err
	}
	m := manifest{
		Slug:        l.Slug,
		SourceURL:   baseURL + "/" + l.Path,
		ServerCount: count,
		RowsWritten: written,
		Complete:    written == count,
		FetchedAt:   time.Now().UTC(),
		PageSize:    l.PageSize,
		OrderBy:     l.OrderBy,
		Bytes:       info.Size(),
	}
	if l.Geometry {
		m.OutSR = "EPSG:4326 (requested via outSR; the layer stores EPSG:26917)"
	}
	return writeManifest(manifestPath, m)
}

func (l layer) queryURL(params url.Values) string {
	return baseURL + "/" + l.Path + "/query?" + params.Encode()
}

func serverCount(client *http.Client, l layer) (int, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("returnCountOnly", "true")
	params.Set("f", "json")

	body, err := get(client, l.queryURL(params))
	if err != nil {
		return 0, err
	}
	var payload struct {
		Count int `json:"count"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, fmt.Errorf("decode count: %w", err)
	}
	if payload.Error != nil {
		return 0, fmt.Errorf("server: %s", payload.Error.Message)
	}
	return payload.Count, nil
}

func fetchPage(client *http.Client, l layer, offset int) ([]json.RawMessage, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "*")
	params.Set("orderByFields", l.OrderBy)
	params.Set("resultOffset", strconv.Itoa(offset))
	params.Set("resultRecordCount", strconv.Itoa(l.PageSize))
	params.Set("f", "json")
	if l.Geometry {
		params.Set("returnGeometry", "true")
		// WGS84, because every other coordinate in this codebase is
		// lat/lon and a UTM-metres column would be a conversion waiting to
		// be forgotten. The server reprojects for free.
		params.Set("outSR", "4326")
	} else {
		params.Set("returnGeometry", "false")
	}

	body, err := get(client, l.queryURL(params))
	if err != nil {
		return nil, err
	}
	var payload queryResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode page at offset %d: %w", offset, err)
	}
	if payload.Error != nil {
		return nil, fmt.Errorf("server at offset %d: %s (%d) %s",
			offset, payload.Error.Message, payload.Error.Code,
			strings.Join(payload.Error.Details, "; "))
	}
	return payload.Features, nil
}

// get performs a GET with bounded retries.
//
// ArcGIS Online returns a 502 or an HTML error page often enough over a
// seventy-request run that a single failure must not cost the whole
// download. The backoff is linear rather than exponential because the
// failures observed here are transient seconds, not a rate limit asking to
// be waited out.
func get(client *http.Client, target string) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		if attempt > 1 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		request, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent",
			"MapleLane/0.4 (road safety; +https://github.com/Aravind-Athraeya/MapleLane)")

		response, err := client.Do(request)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if response.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("HTTP %d: %s", response.StatusCode, snippet(body))
			continue
		}
		return body, nil
	}
	return nil, fmt.Errorf("after 5 attempts: %w", lastErr)
}

func snippet(body []byte) string {
	const limit = 200
	if len(body) > limit {
		return string(body[:limit]) + "..."
	}
	return string(body)
}

func compactJSON(raw json.RawMessage) ([]byte, error) {
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// truncateToWholeLines counts the complete lines in a partial download and
// discards any trailing fragment, returning the number of usable rows.
//
// A process killed mid-write leaves half a record on the end of the file.
// Appending to that would produce a line that is two halves of different
// records, which parses as nothing and would be found much later.
func truncateToWholeLines(path string) (int, error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer file.Close()

	var (
		lines   int
		lastEnd int64
		offset  int64
		buffer  = make([]byte, 1<<20)
	)
	for {
		n, err := file.Read(buffer)
		for i := 0; i < n; i++ {
			if buffer[i] == '\n' {
				lines++
				lastEnd = offset + int64(i) + 1
			}
		}
		offset += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	if lastEnd != offset {
		if err := file.Truncate(lastEnd); err != nil {
			return 0, err
		}
	}
	return lines, nil
}

func readManifest(path string) (manifest, error) {
	var m manifest
	body, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(body, &m)
	return m, err
}

func writeManifest(path string, m manifest) error {
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(body, '\n'), 0o644)
}
