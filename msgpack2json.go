package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

// LogHeader is written at the start of each log file
type LogHeader struct {
	Version   int       `msgpack:"v"`
	StartTime time.Time `msgpack:"st"`
	KeyMap    []string  `msgpack:"km"`
}

// LogFooter is written at the end of each log file
type LogFooter struct {
	EndTime     time.Time `msgpack:"et"`
	RecordCount int       `msgpack:"rc"`
}

func main() {
	// Parse command line flags
	prettyPrint := flag.Bool("pretty", false, "Pretty-print JSON output")
	statsOnly := flag.Bool("stats", false, "Show statistics only, don't output records")
	limit := flag.Int("limit", 0, "Limit number of records to output (0 = all)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <logfile.msgpack>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Convert msgpack log files to JSON format.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s log.msgpack                    # Output all records as line-delimited JSON\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -pretty log.msgpack            # Pretty-print JSON output\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -stats log.msgpack             # Show statistics only\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -limit 100 log.msgpack         # Output first 100 records\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s log.msgpack > output.json      # Save to file\n", os.Args[0])
	}
	flag.Parse()

	// Check for input file
	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	inputFile := flag.Arg(0)

	// Open msgpack log file
	file, err := os.Open(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening file: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	// Create msgpack decoder
	decoder := msgpack.NewDecoder(file)

	// Read header
	var header LogHeader
	if err := decoder.Decode(&header); err != nil {
		fmt.Fprintf(os.Stderr, "Error reading header: %v\n", err)
		os.Exit(1)
	}

	// Print header info to stderr
	fmt.Fprintf(os.Stderr, "Log File: %s\n", inputFile)
	fmt.Fprintf(os.Stderr, "Version: %d\n", header.Version)
	fmt.Fprintf(os.Stderr, "Start Time: %s\n", header.StartTime.Format(time.RFC3339))
	fmt.Fprintf(os.Stderr, "Fields: %d\n", len(header.KeyMap))
	fmt.Fprintf(os.Stderr, "\n")

	if *statsOnly {
		// Just read through to get footer
		recordCount := 0
		var footer LogFooter
		for {
			var obj interface{}
			err := decoder.Decode(&obj)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Reached end of file after %d records\n", recordCount)
				break
			}

			// Check if this is the footer (map instead of array)
			if footerMap, ok := obj.(map[interface{}]interface{}); ok {
				// Try to extract footer data
				if et, ok := footerMap["et"].(time.Time); ok {
					footer.EndTime = et
				}
				if rc, ok := footerMap["rc"].(int64); ok {
					footer.RecordCount = int(rc)
				} else if rc, ok := footerMap["rc"].(int); ok {
					footer.RecordCount = rc
				}
				break
			}
			recordCount++
		}

		// Print statistics
		if !footer.EndTime.IsZero() {
			duration := footer.EndTime.Sub(header.StartTime).Seconds()
			rate := float64(footer.RecordCount) / duration

			fmt.Fprintf(os.Stderr, "End Time: %s\n", footer.EndTime.Format(time.RFC3339))
			fmt.Fprintf(os.Stderr, "Duration: %.2f seconds\n", duration)
			fmt.Fprintf(os.Stderr, "Records: %d\n", footer.RecordCount)
			fmt.Fprintf(os.Stderr, "Sample Rate: %.2f Hz\n", rate)

			// Calculate file size
			fileInfo, _ := file.Stat()
			fileSize := fileInfo.Size()
			avgRecordSize := float64(fileSize) / float64(footer.RecordCount)
			fmt.Fprintf(os.Stderr, "File Size: %.2f MB\n", float64(fileSize)/(1024*1024))
			fmt.Fprintf(os.Stderr, "Avg Record Size: %.0f bytes\n", avgRecordSize)
		} else {
			fmt.Fprintf(os.Stderr, "Records Read: %d\n", recordCount)
			fmt.Fprintf(os.Stderr, "(Footer not found - file may be incomplete)\n")
		}
		return
	}

	// Process records
	recordCount := 0
	for {
		var obj interface{}
		err := decoder.Decode(&obj)
		if err != nil {
			// Reached end of file
			break
		}

		// Check if this is the footer (map instead of array)
		if footerMap, ok := obj.(map[interface{}]interface{}); ok {
			// This is the footer, print stats to stderr
			var footer LogFooter
			if et, ok := footerMap["et"].(time.Time); ok {
				footer.EndTime = et
			}
			if rc, ok := footerMap["rc"].(int64); ok {
				footer.RecordCount = int(rc)
			} else if rc, ok := footerMap["rc"].(int); ok {
				footer.RecordCount = rc
			}

			if !footer.EndTime.IsZero() {
				duration := footer.EndTime.Sub(header.StartTime).Seconds()
				rate := float64(footer.RecordCount) / duration
				fmt.Fprintf(os.Stderr, "\nEnd Time: %s\n", footer.EndTime.Format(time.RFC3339))
				fmt.Fprintf(os.Stderr, "Duration: %.2f seconds\n", duration)
				fmt.Fprintf(os.Stderr, "Records: %d\n", footer.RecordCount)
				fmt.Fprintf(os.Stderr, "Sample Rate: %.2f Hz\n", rate)
			}
			break
		}

		// Convert array to slice of interfaces
		arr, ok := obj.([]interface{})
		if !ok {
			fmt.Fprintf(os.Stderr, "Warning: Expected array at record %d, got %T\n", recordCount+1, obj)
			continue
		}

		// Check array length matches key map
		if len(arr) != len(header.KeyMap) {
			fmt.Fprintf(os.Stderr, "Warning: Record %d has %d values but key map has %d keys\n",
				recordCount+1, len(arr), len(header.KeyMap))
		}

		// Reconstruct JSON object
		record := make(map[string]interface{})
		for i, key := range header.KeyMap {
			if i < len(arr) {
				record[key] = arr[i]
			}
		}

		// Output JSON
		var jsonBytes []byte
		if *prettyPrint {
			jsonBytes, err = json.MarshalIndent(record, "", "  ")
		} else {
			jsonBytes, err = json.Marshal(record)
		}

		if err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding JSON for record %d: %v\n", recordCount+1, err)
			continue
		}

		fmt.Println(string(jsonBytes))

		recordCount++

		// Check limit
		if *limit > 0 && recordCount >= *limit {
			fmt.Fprintf(os.Stderr, "\nReached limit of %d records\n", *limit)
			break
		}
	}

	fmt.Fprintf(os.Stderr, "\nTotal records output: %d\n", recordCount)
}
