import * as L from 'leaflet';

/**
 * Custom marker for the rover showing position and heading
 */
export class RoverMarker {
  private marker: L.Marker;

  constructor(map: L.Map, lat: number, lon: number) {

    // Create custom rover icon with heading arrow
    const icon = this.createRoverIcon(0);

    this.marker = L.marker([lat, lon], {
      icon,
      zIndexOffset: 1000, // Keep rover on top
    });

    this.marker.addTo(map);
    this.marker.bindPopup('Rover Position');
  }

  /**
   * Create a custom SVG icon showing rover heading
   */
  private createRoverIcon(heading: number): L.DivIcon {
    const size = 40;
    const svg = `
      <svg width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" xmlns="http://www.w3.org/2000/svg">
        <g transform="rotate(${heading} ${size / 2} ${size / 2})">
          <!-- Rover body -->
          <circle cx="${size / 2}" cy="${size / 2}" r="12" fill="#667eea" stroke="#ffffff" stroke-width="2"/>

          <!-- Direction arrow -->
          <path d="M ${size / 2} 8 L ${size / 2 + 6} 20 L ${size / 2} 16 L ${size / 2 - 6} 20 Z"
                fill="#4ade80" stroke="#ffffff" stroke-width="1"/>
        </g>

        <!-- Outer glow ring -->
        <circle cx="${size / 2}" cy="${size / 2}" r="16" fill="none"
                stroke="#667eea" stroke-width="2" opacity="0.3"/>
      </svg>
    `;

    return L.divIcon({
      html: svg,
      className: 'rover-marker',
      iconSize: [size, size],
      iconAnchor: [size / 2, size / 2],
    });
  }

  /**
   * Update rover position
   */
  public updatePosition(lat: number, lon: number): void {
    this.marker.setLatLng([lat, lon]);
  }

  /**
   * Update rover heading (in degrees, 0 = North)
   */
  public updateHeading(heading: number): void {
    const icon = this.createRoverIcon(heading);
    this.marker.setIcon(icon);
  }

  /**
   * Update both position and heading
   */
  public update(lat: number, lon: number, heading: number): void {
    this.updatePosition(lat, lon);
    this.updateHeading(heading);
  }

  /**
   * Update popup content
   */
  public updatePopup(content: string): void {
    this.marker.setPopupContent(content);
  }

  /**
   * Remove marker from map
   */
  public remove(): void {
    this.marker.remove();
  }

  /**
   * Get current position
   */
  public getPosition(): L.LatLng {
    return this.marker.getLatLng();
  }
}
