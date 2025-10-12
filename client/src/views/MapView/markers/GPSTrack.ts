import * as L from 'leaflet';

interface TrackPoint {
  lat: number;
  lon: number;
  timestamp: number;
  fixQuality: number;
}

/**
 * Manages GPS track visualization on the map
 * Stores up to 100k points
 */
export class GPSTrack {
  private map: L.Map;
  private points: TrackPoint[] = [];
  private polyline: L.Polyline | null = null;
  private maxPoints = 100000; // Maximum track points to store

  constructor(map: L.Map, maxPoints = 100000) {
    this.map = map;
    this.maxPoints = maxPoints;
  }

  /**
   * Add a new point to the track
   * Stores all points up to maxPoints without filtering
   */
  public addPoint(lat: number, lon: number, fixQuality: number): void {
    // Don't add invalid coordinates
    if (lat === 0 && lon === 0) return;

    const newPoint: TrackPoint = {
      lat,
      lon,
      timestamp: Date.now(),
      fixQuality,
    };

    this.points.push(newPoint);

    // Keep only the most recent maxPoints
    if (this.points.length > this.maxPoints) {
      this.points.shift();
    }

    this.updatePolyline();
  }

  /**
   * Get color based on fix quality
   */
  private getColorForFixQuality(quality: number): string {
    switch (quality) {
      case 4:
        return '#4ade80'; // Green for RTK Fixed (best)
      case 5:
        return '#fbbf24'; // Yellow for RTK Float
      case 2:
        return '#fb923c'; // Orange for DGPS
      case 1:
        return '#ef4444'; // Red for standard GPS
      default:
        return '#a0a0a0'; // Gray for no fix
    }
  }

  /**
   * Update the polyline on the map
   */
  private updatePolyline(): void {
    // Remove existing polyline
    if (this.polyline) {
      this.polyline.remove();
    }

    if (this.points.length < 2) return;

    // Use all points for now (no simplification)
    const latLngs = this.points.map(p => L.latLng(p.lat, p.lon));

    // Use average fix quality for color
    const avgQuality = this.points.reduce((sum, p) => sum + p.fixQuality, 0) / this.points.length;

    this.polyline = L.polyline(latLngs, {
      color: this.getColorForFixQuality(Math.round(avgQuality)),
      weight: 3,
      opacity: 0.7,
      smoothFactor: 1,
    });

    this.polyline.addTo(this.map);

    // Add popup showing track info
    const startTime = new Date(this.points[0].timestamp);
    const endTime = new Date(this.points[this.points.length - 1].timestamp);
    const duration = (endTime.getTime() - startTime.getTime()) / 1000; // seconds

    this.polyline.bindPopup(`
      <b>GPS Track</b><br>
      Points: ${this.points.length}<br>
      Duration: ${Math.floor(duration / 60)}m ${Math.floor(duration % 60)}s<br>
      Start: ${startTime.toLocaleTimeString()}
    `);
  }

  /**
   * Clear all track points
   */
  public clear(): void {
    this.points = [];
    if (this.polyline) {
      this.polyline.remove();
      this.polyline = null;
    }
  }

  /**
   * Get number of points in track
   */
  public getPointCount(): number {
    return this.points.length;
  }

  /**
   * Get all track points
   */
  public getPoints(): TrackPoint[] {
    return [...this.points];
  }

  /**
   * Fit map to show entire track
   */
  public fitBounds(padding = 50): void {
    if (this.points.length === 0) return;

    const latLngs = this.points.map(p => L.latLng(p.lat, p.lon));
    const bounds = L.latLngBounds(latLngs);
    this.map.fitBounds(bounds, { padding: [padding, padding] });
  }

  /**
   * Export track as GeoJSON
   */
  public exportGeoJSON(): any {
    return {
      type: 'Feature',
      properties: {
        name: 'Rover GPS Track',
        pointCount: this.points.length,
        startTime: this.points[0]?.timestamp,
        endTime: this.points[this.points.length - 1]?.timestamp,
      },
      geometry: {
        type: 'LineString',
        coordinates: this.points.map(p => [p.lon, p.lat, p.fixQuality]),
      },
    };
  }
}
