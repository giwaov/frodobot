import * as L from 'leaflet';

/**
 * Custom grid layer showing lat/lon lines
 * Useful for precise positioning at high zoom levels
 */
export class GridLayer extends L.LayerGroup {
  private map: L.Map | null = null;
  private gridLines: L.Polyline[] = [];

  constructor() {
    super();
  }

  onAdd(map: L.Map): this {
    this.map = map;
    this.updateGrid();

    // Update grid when map moves or zooms
    map.on('moveend', () => this.updateGrid());
    map.on('zoomend', () => this.updateGrid());

    return this;
  }

  onRemove(map: L.Map): this {
    this.clearGrid();
    map.off('moveend');
    map.off('zoomend');
    this.map = null;
    return this;
  }

  private clearGrid(): void {
    this.gridLines.forEach(line => this.removeLayer(line));
    this.gridLines = [];
  }

  private updateGrid(): void {
    if (!this.map) return;

    this.clearGrid();

    const bounds = this.map.getBounds();
    const zoom = this.map.getZoom();

    // Calculate grid spacing based on zoom level
    let spacing = this.getGridSpacing(zoom);

    // Get bounds in decimal degrees
    const south = bounds.getSouth();
    const north = bounds.getNorth();
    const west = bounds.getWest();
    const east = bounds.getEast();

    // Round to grid lines
    const startLat = Math.floor(south / spacing) * spacing;
    const startLon = Math.floor(west / spacing) * spacing;

    // Draw latitude lines (horizontal)
    for (let lat = startLat; lat <= north; lat += spacing) {
      const line = L.polyline(
        [[lat, west], [lat, east]],
        {
          color: '#667eea',
          weight: 1,
          opacity: 0.3,
          dashArray: '5, 5',
        }
      );
      this.addLayer(line);
      this.gridLines.push(line);
    }

    // Draw longitude lines (vertical)
    for (let lon = startLon; lon <= east; lon += spacing) {
      const line = L.polyline(
        [[south, lon], [north, lon]],
        {
          color: '#667eea',
          weight: 1,
          opacity: 0.3,
          dashArray: '5, 5',
        }
      );
      this.addLayer(line);
      this.gridLines.push(line);
    }
  }

  private getGridSpacing(zoom: number): number {
    // Grid spacing in decimal degrees based on zoom level
    // At equator: 1° ≈ 111km, 0.001° ≈ 111m, 0.00001° ≈ 1.11m
    if (zoom >= 28) return 0.000001;  // ~0.1 meter
    if (zoom >= 26) return 0.000002;  // ~0.2 meter
    if (zoom >= 24) return 0.000005;  // ~0.5 meter
    if (zoom >= 22) return 0.00001;   // ~1 meter
    if (zoom >= 20) return 0.00005;   // ~5 meters
    if (zoom >= 18) return 0.0001;    // ~10 meters
    if (zoom >= 16) return 0.0005;    // ~50 meters
    if (zoom >= 14) return 0.001;     // ~100 meters
    if (zoom >= 12) return 0.005;     // ~500 meters
    if (zoom >= 10) return 0.01;      // ~1 km
    return 0.1;                       // ~10 km
  }
}
