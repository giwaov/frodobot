import * as L from 'leaflet';

/**
 * Custom marker for RTK base station
 */
export class BaseStationMarker {
  private marker: L.Marker | null = null;
  private circle: L.Circle | null = null;
  private map: L.Map;

  constructor(map: L.Map) {
    this.map = map;
  }

  /**
   * Create custom base station icon
   */
  private createBaseStationIcon(): L.DivIcon {
    const size = 32;
    const svg = `
      <svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" xmlns="http://www.w3.org/2000/svg">
        <!-- Tower base -->
        <rect x="${size / 2 - 3}" y="${size / 2}" width="6" height="12" fill="#fbbf24" stroke="#ffffff" stroke-width="1"/>

        <!-- Tower top (triangle) -->
        <path d="M ${size / 2} 6 L ${size / 2 + 8} ${size / 2} L ${size / 2 - 8} ${size / 2} Z"
              fill="#fbbf24" stroke="#ffffff" stroke-width="1"/>

        <!-- Signal waves -->
        <path d="M ${size / 2 - 12} ${size / 2 - 4} Q ${size / 2 - 14} ${size / 2} ${size / 2 - 12} ${size / 2 + 4}"
              fill="none" stroke="#fbbf24" stroke-width="2" opacity="0.6"/>
        <path d="M ${size / 2 + 12} ${size / 2 - 4} Q ${size / 2 + 14} ${size / 2} ${size / 2 + 12} ${size / 2 + 4}"
              fill="none" stroke="#fbbf24" stroke-width="2" opacity="0.6"/>

        <!-- Background circle -->
        <circle cx="${size / 2}" cy="${size / 2}" r="14" fill="rgba(251, 191, 36, 0.1)"
                stroke="#fbbf24" stroke-width="1" stroke-dasharray="2,2"/>
      </svg>
    `;

    return L.divIcon({
      html: svg,
      className: 'base-station-marker',
      iconSize: [size, size],
      iconAnchor: [size / 2, size / 2],
    });
  }

  /**
   * Show base station marker and coverage circle
   */
  public show(lat: number, lon: number, info?: { id?: string; distance?: number }): void {
    // Remove existing marker if present
    this.hide();

    // Create marker
    const icon = this.createBaseStationIcon();
    this.marker = L.marker([lat, lon], { icon });
    this.marker.addTo(this.map);

    // Create popup content
    let popupContent = '<b>RTK Base Station</b><br>';
    if (info?.id) {
      popupContent += `ID: ${info.id}<br>`;
    }
    if (info?.distance !== undefined) {
      popupContent += `Distance: ${info.distance.toFixed(2)} km`;
    }
    this.marker.bindPopup(popupContent);

    // Add coverage circle (typical RTK range ~30km, but we'll show 20km for clarity)
    this.circle = L.circle([lat, lon], {
      radius: 20000, // 20km in meters
      color: '#fbbf24',
      fillColor: '#fbbf24',
      fillOpacity: 0.05,
      weight: 1,
      dashArray: '5, 10',
    });
    this.circle.addTo(this.map);

    // Add tooltip
    this.marker.bindTooltip('Base Station', {
      permanent: false,
      direction: 'top',
    });
  }

  /**
   * Update base station info
   */
  public updateInfo(info: { id?: string; distance?: number }): void {
    if (!this.marker) return;

    let popupContent = '<b>RTK Base Station</b><br>';
    if (info.id) {
      popupContent += `ID: ${info.id}<br>`;
    }
    if (info.distance !== undefined) {
      popupContent += `Distance: ${info.distance.toFixed(2)} km`;
    }
    this.marker.setPopupContent(popupContent);
  }

  /**
   * Hide base station marker
   */
  public hide(): void {
    if (this.marker) {
      this.marker.remove();
      this.marker = null;
    }
    if (this.circle) {
      this.circle.remove();
      this.circle = null;
    }
  }

  /**
   * Check if base station is visible
   */
  public isVisible(): boolean {
    return this.marker !== null;
  }

  /**
   * Get current position (if visible)
   */
  public getPosition(): L.LatLng | null {
    return this.marker ? this.marker.getLatLng() : null;
  }
}
