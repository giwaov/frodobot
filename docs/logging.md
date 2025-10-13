# Data Logging System

The webserver includes a built-in data logging system that records sensor data streams to disk in a compressed msgpack format for later playback and analysis.

## Features

- **Independent logging at 50 Hz** - Runs in dedicated goroutine, no WebSocket connection needed
- **Msgpack encoding** - Efficient binary format, much smaller than JSON
- **Key dictionary compression** - Keys stored once in header, reducing file size by 60-70%
- **Streaming architecture** - Data written continuously to disk without buffering in memory
- **REST API control** - Start, stop, pause, and resume logging via HTTP
- **File management** - List, download, and delete log files
- **Zero overhead when disabled** - No performance impact when not actively logging

## Log File Format

Log files are stored in `/data/logs/` with the naming convention:
```
log_YYYYMMDD_HHMMSS.msgpack
```

Each file contains:
1. **Header** - Version, start time, and key mapping
2. **Records** - Sensor data as arrays (values only, no keys)
3. **Footer** - End time and record count

### Example Structure
```
Header: {
  "v": 1,
  "st": "2025-10-12T10:30:00Z",
  "km": ["battery", "latitude", "longitude", ...]
}

Record 1: [21, 37.7749, -122.4194, ...]
Record 2: [21, 37.7750, -122.4195, ...]
...

Footer: {
  "et": "2025-10-12T11:30:00Z",
  "rc": 36000
}
```

## REST API

### Start Logging

Start a new logging session. Creates a new log file with timestamp.

**Request:**
```bash
curl -X POST http://192.168.4.1:3000/api/log/start
```

**Response:**
```json
{
  "success": true,
  "message": "Logging started",
  "status": {
    "active": true,
    "paused": false,
    "record_count": 0,
    "current_file": "log_20251012_103000.msgpack",
    "start_time": "2025-10-12T10:30:00Z",
    "duration_seconds": 0
  }
}
```

### Stop Logging

Stop the current logging session and close the file.

**Request:**
```bash
curl -X POST http://192.168.4.1:3000/api/log/stop
```

**Response:**
```json
{
  "success": true,
  "message": "Logging stopped"
}
```

### Pause Logging

Temporarily pause logging without closing the file. Data will not be recorded until resumed.

**Request:**
```bash
curl -X POST http://192.168.4.1:3000/api/log/pause
```

**Response:**
```json
{
  "success": true,
  "message": "Logging paused",
  "status": {
    "active": true,
    "paused": true,
    "record_count": 1234,
    ...
  }
}
```

### Resume Logging

Resume a paused logging session.

**Request:**
```bash
curl -X POST http://192.168.4.1:3000/api/log/resume
```

**Response:**
```json
{
  "success": true,
  "message": "Logging resumed",
  "status": {
    "active": true,
    "paused": false,
    ...
  }
}
```

### Get Logging Status

Check the current logging status.

**Request:**
```bash
curl http://192.168.4.1:3000/api/log/status
```

**Response (when active):**
```json
{
  "active": true,
  "paused": false,
  "record_count": 36000,
  "current_file": "log_20251012_103000.msgpack",
  "start_time": "2025-10-12T10:30:00Z",
  "duration_seconds": 3600
}
```

**Response (when inactive):**
```json
{
  "active": false,
  "paused": false,
  "record_count": 0
}
```

### List Logs

Get a list of all available log files with metadata.

**Request:**
```bash
curl http://192.168.4.1:3000/api/logs
```

**Response:**
```json
[
  {
    "filename": "log_20251012_103000.msgpack",
    "start_time": "2025-10-12T10:30:00Z",
    "end_time": "2025-10-12T11:30:00Z",
    "record_count": 36000,
    "size_bytes": 4521893,
    "active": false
  },
  {
    "filename": "log_20251012_140000.msgpack",
    "start_time": "2025-10-12T14:00:00Z",
    "record_count": 12000,
    "size_bytes": 1523841,
    "active": true
  }
]
```

### Delete Log

Delete a specific log file.

**Request:**
```bash
curl -X DELETE http://192.168.4.1:3000/api/logs \
  -H "Content-Type: application/json" \
  -d '{"filename": "log_20251012_103000.msgpack"}'
```

**Response:**
```json
{
  "success": true,
  "message": "Log deleted"
}
```

### Download Log

Download a log file for offline analysis.

**Request:**
```bash
# Download via browser
http://192.168.4.1:3000/logs/log_20251012_103000.msgpack

# Download via curl
curl -O http://192.168.4.1:3000/logs/log_20251012_103000.msgpack
```

## Usage Examples

### Record a 10-minute test drive

```bash
# Start logging
curl -X POST http://192.168.4.1:3000/api/log/start

# Drive the robot for 10 minutes...

# Stop logging
curl -X POST http://192.168.4.1:3000/api/log/stop

# Download the log
curl -O http://192.168.4.1:3000/logs/$(curl -s http://192.168.4.1:3000/api/logs | jq -r '.[0].filename')
```

### Check disk space usage

```bash
# List logs with sizes
curl http://192.168.4.1:3000/api/logs | jq '.[] | {filename, size_mb: (.size_bytes / 1048576 | round)}'
```

### Automated logging script

```bash
#!/bin/bash
# Start logging at program start
curl -X POST http://192.168.4.1:3000/api/log/start

# Run your robot program
./my_robot_program.sh

# Stop logging when done
curl -X POST http://192.168.4.1:3000/api/log/stop
```

## Reading Log Files

Log files are encoded in msgpack format. You can use the included `msgpack2json` command-line tool or any msgpack library to decode them.

### Using msgpack2json Tool

The `msgpack2json` tool is included with the webserver and deployed to `/data/apps/msgpack2json` on the device. It converts msgpack log files to JSON format for easy analysis.

#### Command Line Options

```bash
msgpack2json [options] <logfile.msgpack>

Options:
  -pretty         Pretty-print JSON output
  -stats          Show statistics only, don't output records
  -limit N        Limit number of records to output (0 = all)
```

#### Examples

**Show statistics:**
```bash
/data/apps/msgpack2json -stats /data/logs/log_20251013_013607.msgpack
```

Output:
```
Log File: /data/logs/log_20251013_013607.msgpack
Version: 1
Start Time: 2025-10-13T01:36:07Z
Fields: 32

End Time: 2025-10-13T01:36:45Z
Duration: 37.79 seconds
Records: 1807
Sample Rate: 47.81 Hz
File Size: 3.17 MB
Avg Record Size: 1857 bytes
```

**Convert to JSON (line-delimited):**
```bash
/data/apps/msgpack2json /data/logs/log_20251013_013607.msgpack > output.json
```

**Convert first 100 records with pretty-print:**
```bash
/data/apps/msgpack2json -pretty -limit 100 /data/logs/log_20251013_013607.msgpack > sample.json
```

**Pipe to jq for analysis:**
```bash
/data/apps/msgpack2json /data/logs/log_20251013_013607.msgpack | jq -s '[.[] | {timestamp, latitude, longitude, satellites}]'
```

**Extract GPS track:**
```bash
/data/apps/msgpack2json /data/logs/log_20251013_013607.msgpack | \
  jq -r '.[] | "\(.latitude),\(.longitude),\(.altitude)"' > track.csv
```

### Using Msgpack Libraries

If you need more control, you can use msgpack libraries directly:

### Python Example

```python
import msgpack

# Read log file
with open('log_20251012_103000.msgpack', 'rb') as f:
    unpacker = msgpack.Unpacker(f, raw=False)

    # Read header
    header = next(unpacker)
    print(f"Log version: {header['v']}")
    print(f"Start time: {header['st']}")
    print(f"Keys: {header['km']}")

    # Read records
    records = []
    for record in unpacker:
        # Last record is the footer (dict instead of list)
        if isinstance(record, dict):
            print(f"End time: {record['et']}")
            print(f"Record count: {record['rc']}")
            break

        # Convert array to dict using key map
        data = dict(zip(header['km'], record))
        records.append(data)

    print(f"Total records read: {len(records)}")
```

### JavaScript Example

```javascript
const msgpack = require('msgpack-lite');
const fs = require('fs');

// Read log file
const buffer = fs.readFileSync('log_20251012_103000.msgpack');
const decoder = msgpack.createDecodeStream();

let header = null;
let records = [];

decoder.on('data', (obj) => {
  if (!header) {
    header = obj;
    console.log(`Log version: ${header.v}`);
    console.log(`Start time: ${header.st}`);
    console.log(`Keys: ${header.km}`);
  } else if (Array.isArray(obj)) {
    // Convert array to object using key map
    const data = {};
    header.km.forEach((key, i) => {
      data[key] = obj[i];
    });
    records.push(data);
  } else {
    // Footer
    console.log(`End time: ${obj.et}`);
    console.log(`Record count: ${obj.rc}`);
  }
});

decoder.write(buffer);
decoder.end();

console.log(`Total records: ${records.length}`);
```

### Go Example

```go
package main

import (
    "fmt"
    "os"
    "github.com/vmihailenco/msgpack/v5"
)

type LogHeader struct {
    Version   int       `msgpack:"v"`
    StartTime string    `msgpack:"st"`
    KeyMap    []string  `msgpack:"km"`
}

type LogFooter struct {
    EndTime     string `msgpack:"et"`
    RecordCount int    `msgpack:"rc"`
}

func main() {
    file, _ := os.Open("log_20251012_103000.msgpack")
    defer file.Close()

    decoder := msgpack.NewDecoder(file)

    // Read header
    var header LogHeader
    decoder.Decode(&header)
    fmt.Printf("Log version: %d\n", header.Version)
    fmt.Printf("Keys: %v\n", header.KeyMap)

    // Read records
    records := [][]interface{}{}
    for {
        var record []interface{}
        err := decoder.Decode(&record)
        if err != nil {
            break
        }
        records = append(records, record)
    }

    fmt.Printf("Total records: %d\n", len(records))
}
```

## File Size Estimates

Based on 50 Hz independent logging rate:

| Duration | Records | File Size (approx) |
|----------|---------|-------------------|
| 1 minute | 3,000 | 5.5 MB |
| 10 minutes | 30,000 | 55 MB |
| 1 hour | 180,000 | 330 MB |

**Note:** File size varies based on GPS fix quality, number of satellites, and sensor data complexity. The key dictionary compression reduces file size by approximately 60-70% compared to plain JSON. Average record size is ~1.8 KB in msgpack format.

## Performance Considerations

- **Sample Rate**: ~48 Hz actual rate (targeting 50 Hz, slight variance due to system overhead)
- **CPU Impact**: Minimal (<2% CPU overhead at 50 Hz)
- **Disk I/O**: Data synced to disk every 100 records (every 2 seconds at 50 Hz)
- **Memory Usage**: ~100 KB per active logging session
- **Independent Operation**: Runs in dedicated goroutine, no WebSocket connection required

## Troubleshooting

### Logging won't start

**Error:** `"error": "failed to create log file"`

**Solution:**
```bash
# Check if /data/logs directory exists and is writable
adb shell "ls -ld /data/logs"

# Create if missing
adb shell "mkdir -p /data/logs && chmod 755 /data/logs"
```

### Disk full

**Error:** `"error": "no space left on device"`

**Solution:**
```bash
# Check disk usage
adb shell "df -h /data"

# Delete old logs
curl -X DELETE http://192.168.4.1:3000/api/logs -d '{"filename": "old_log.msgpack"}'
```

### Log file corrupted

If a log file is corrupted (e.g., from unexpected shutdown), you can still recover partial data:

```python
import msgpack

with open('corrupted_log.msgpack', 'rb') as f:
    unpacker = msgpack.Unpacker(f, raw=False)

    try:
        header = next(unpacker)
        records = []
        for record in unpacker:
            if isinstance(record, list):
                records.append(record)
    except:
        print(f"Recovered {len(records)} records before corruption")
```

## Best Practices

1. **Stop logging before shutdown** - Ensures footer is written with metadata
2. **Monitor disk space** - Check available space before long recordings
3. **Download and archive** - Offload logs to external storage for long-term analysis
4. **Use pause/resume** - Temporarily stop recording during stationary periods
5. **Descriptive filenames** - Consider renaming logs after recording (e.g., `test_drive_park.msgpack`)

## Future Enhancements

Potential improvements for future versions:

- **Compression** - Add gzip compression for even smaller files
- **Metadata tagging** - Add custom tags/notes to log files
- **Circular buffer** - Auto-delete old logs when disk is full
- **Replay server** - Stream logged data back via WebSocket
- **Log viewer** - Web UI for browsing and visualizing logs
- **Export formats** - Convert to CSV, ROS bag, or other formats
