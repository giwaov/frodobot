#!/usr/bin/env python3
"""
Find the closest RTK2Go base stations to current GPS position.

Usage:
    python3 find_closest_rtk.py [--server IP] [--lat LAT] [--lon LON] [--count N]
"""

import argparse
import json
import math
import sys
import urllib.request
from typing import List, Tuple


def haversine_distance(lat1: float, lon1: float, lat2: float, lon2: float) -> float:
    """
    Calculate the great circle distance between two points on Earth.
    Returns distance in kilometers.
    """
    R = 6371  # Earth radius in kilometers

    # Convert to radians
    lat1, lon1, lat2, lon2 = map(math.radians, [lat1, lon1, lat2, lon2])

    # Haversine formula
    dlat = lat2 - lat1
    dlon = lon2 - lon1
    a = math.sin(dlat/2)**2 + math.cos(lat1) * math.cos(lat2) * math.sin(dlon/2)**2
    c = 2 * math.asin(math.sqrt(a))

    return R * c


def get_current_position(server_ip: str = "10.227.1.117") -> Tuple[float, float]:
    """Get current GPS position from webserver API."""
    try:
        url = f"http://{server_ip}:3000/data"
        with urllib.request.urlopen(url, timeout=5) as response:
            data = json.loads(response.read())
            lat = data.get('latitude', 0)
            lon = data.get('longitude', 0)

            if lat == 0 and lon == 0:
                raise ValueError("No GPS fix available")

            print(f"Current position: {lat:.6f}°N, {lon:.6f}°W")
            return lat, lon
    except Exception as e:
        print(f"Error getting current position: {e}", file=sys.stderr)
        sys.exit(1)


def fetch_rtk2go_sourcetable() -> str:
    """Fetch the sourcetable from RTK2Go NTRIP caster."""
    try:
        print("Fetching RTK2Go sourcetable...")

        # Create request with NTRIP headers to get sourcetable
        req = urllib.request.Request(
            "http://rtk2go.com:2101",
            headers={
                "Ntrip-Version": "Ntrip/2.0",
                "User-Agent": "NTRIP Python Client"
            }
        )

        with urllib.request.urlopen(req, timeout=10) as response:
            data = response.read().decode('utf-8', errors='ignore')
            return data
    except Exception as e:
        print(f"Error fetching sourcetable: {e}", file=sys.stderr)
        sys.exit(1)


def parse_sourcetable(sourcetable: str) -> List[dict]:
    """
    Parse NTRIP sourcetable and extract stream information.

    STR format:
    STR;mountpoint;identifier;format;format-details;carrier;nav-system;network;country;lat;lon;nmea;solution;generator;compr-encryp;authentication;fee;bitrate;misc
    """
    streams = []

    for line in sourcetable.split('\n'):
        if not line.startswith('STR;'):
            continue

        parts = line.split(';')
        if len(parts) < 11:
            continue

        try:
            # Parse coordinates
            lat = float(parts[9]) if parts[9] else None
            lon = float(parts[10]) if parts[10] else None

            # Skip entries without valid coordinates
            if lat is None or lon is None or (lat == 0 and lon == 0):
                continue

            stream = {
                'mountpoint': parts[1],
                'identifier': parts[2],
                'format': parts[3],
                'country': parts[8] if len(parts) > 8 else '',
                'latitude': lat,
                'longitude': lon,
                'nmea': parts[11] if len(parts) > 11 else '',
                'generator': parts[13] if len(parts) > 13 else '',
                'authentication': parts[14] if len(parts) > 14 else '',
            }
            streams.append(stream)
        except (ValueError, IndexError):
            continue

    return streams


def find_closest_stations(
    current_lat: float,
    current_lon: float,
    streams: List[dict],
    count: int = 10
) -> List[dict]:
    """Find the closest base stations to current position."""

    # Calculate distance to each station
    for stream in streams:
        distance = haversine_distance(
            current_lat, current_lon,
            stream['latitude'], stream['longitude']
        )
        stream['distance_km'] = distance

    # Sort by distance and return top N
    streams.sort(key=lambda x: x['distance_km'])
    return streams[:count]


def print_results(stations: List[dict], current_lat: float, current_lon: float):
    """Print the results in a nice format."""

    print(f"\n{'='*100}")
    print(f"Closest RTK2Go Base Stations")
    print(f"Your location: {current_lat:.6f}°N, {current_lon:.6f}°W")
    print(f"{'='*100}\n")

    # Table header
    print(f"{'#':<3} {'Mountpoint':<25} {'Distance':<12} {'Location':<15} {'Description'}")
    print(f"{'-'*100}")

    for i, station in enumerate(stations, 1):
        # Format distance with status indicator
        dist = station['distance_km']
        if dist < 20:
            status = "★★★ Excellent"
        elif dist < 50:
            status = "★★  Good"
        elif dist < 100:
            status = "★   Fair"
        else:
            status = "    Too far"

        # Format location
        lat_dir = "N" if station['latitude'] >= 0 else "S"
        lon_dir = "E" if station['longitude'] >= 0 else "W"
        location = f"{abs(station['latitude']):.2f}°{lat_dir},{abs(station['longitude']):.2f}°{lon_dir}"

        # Truncate description if too long
        description = station['identifier'][:50]

        print(f"{i:<3} {station['mountpoint']:<25} {dist:>6.1f} km {status:<12} {location:<15} {description}")

    # Print recommendation
    if stations:
        best = stations[0]
        print(f"\n{'='*100}")
        print(f"RECOMMENDATION:")
        print(f"  Mountpoint: {best['mountpoint']}")
        print(f"  Distance:   {best['distance_km']:.1f} km")
        print(f"  Location:   {best['identifier']}")
        print(f"  Format:     {best['format']}")
        print(f"\nTo configure this mountpoint, run:")
        print(f"  curl -X POST http://10.227.1.117:3000/api/rtk-config \\")
        print(f"    -H 'Content-Type: application/json' \\")
        print(f"    -d '{{")
        print(f"      \"enabled\": true,")
        print(f"      \"service\": \"rtk2go\",")
        print(f"      \"host\": \"rtk2go.com\",")
        print(f"      \"port\": 2101,")
        print(f"      \"mountpoint\": \"{best['mountpoint']}\",")
        print(f"      \"username\": \"your@email.com\",")
        print(f"      \"password\": \"none\",")
        print(f"      \"gga_interval_seconds\": 10,")
        print(f"      \"reconnect_interval_seconds\": 30")
        print(f"    }}'")
        print(f"{'='*100}\n")


def main():
    parser = argparse.ArgumentParser(
        description='Find closest RTK2Go base stations to current GPS position'
    )
    parser.add_argument(
        '--server',
        default='10.227.1.117',
        help='Webserver IP address (default: 10.227.1.117)'
    )
    parser.add_argument(
        '--lat',
        type=float,
        help='Manual latitude (overrides GPS position)'
    )
    parser.add_argument(
        '--lon',
        type=float,
        help='Manual longitude (overrides GPS position)'
    )
    parser.add_argument(
        '--count',
        type=int,
        default=10,
        help='Number of stations to show (default: 10)'
    )
    parser.add_argument(
        '--country',
        help='Filter by country code (e.g., USA, CAN, GBR)'
    )

    args = parser.parse_args()

    # Get current position
    if args.lat is not None and args.lon is not None:
        current_lat = args.lat
        current_lon = args.lon
        print(f"Using manual position: {current_lat:.6f}°N, {current_lon:.6f}°W")
    else:
        current_lat, current_lon = get_current_position(args.server)

    # Fetch and parse sourcetable
    sourcetable = fetch_rtk2go_sourcetable()
    streams = parse_sourcetable(sourcetable)

    print(f"Found {len(streams)} base stations with valid coordinates")

    # Filter by country if specified
    if args.country:
        streams = [s for s in streams if s['country'].upper() == args.country.upper()]
        print(f"Filtered to {len(streams)} stations in {args.country}")

    # Find closest stations
    closest = find_closest_stations(current_lat, current_lon, streams, args.count)

    if not closest:
        print("No base stations found!")
        sys.exit(1)

    # Print results
    print_results(closest, current_lat, current_lon)


if __name__ == '__main__':
    main()
