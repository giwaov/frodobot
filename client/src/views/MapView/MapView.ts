import { View } from '../View';
import { SensorData } from '../../types';

/**
 * Map view showing GPS position and rover location
 * TODO: Implement map functionality with Leaflet or similar
 */
export class MapView implements View {
  private container: HTMLElement;
  private isActive = false;

  constructor(container: HTMLElement) {
    this.container = container;
    this.initPlaceholder();
  }

  private initPlaceholder(): void {
    this.container.innerHTML = `
      <div style="
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        height: 100%;
        color: #e0e0e0;
        text-align: center;
        padding: 40px;
      ">
        <div style="font-size: 48px; margin-bottom: 20px;">🗺️</div>
        <h2 style="margin-bottom: 10px;">Map View</h2>
        <p style="color: #a0a0a0; max-width: 500px;">
          Interactive map showing rover position, GPS track, and base station location will be displayed here.
        </p>
        <div style="
          margin-top: 30px;
          padding: 20px;
          background: rgba(255, 255, 255, 0.05);
          border-radius: 8px;
          max-width: 400px;
        ">
          <div style="display: grid; grid-template-columns: auto 1fr; gap: 10px 20px; text-align: left;">
            <div style="color: #a0a0a0;">Latitude:</div>
            <div id="map-lat" style="font-family: monospace;">--</div>
            <div style="color: #a0a0a0;">Longitude:</div>
            <div id="map-lon" style="font-family: monospace;">--</div>
            <div style="color: #a0a0a0;">Altitude:</div>
            <div id="map-alt" style="font-family: monospace;">--</div>
            <div style="color: #a0a0a0;">Fix Quality:</div>
            <div id="map-fix" style="font-family: monospace;">--</div>
          </div>
        </div>
      </div>
    `;
  }

  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'flex';
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  public onDataUpdate(data: SensorData): void {
    if (!this.isActive) return;

    // Update GPS coordinates in the placeholder
    const latEl = document.getElementById('map-lat');
    const lonEl = document.getElementById('map-lon');
    const altEl = document.getElementById('map-alt');
    const fixEl = document.getElementById('map-fix');

    if (latEl) latEl.textContent = data.latitude !== 0 ? data.latitude.toFixed(6) + '°' : '--';
    if (lonEl) lonEl.textContent = data.longitude !== 0 ? data.longitude.toFixed(6) + '°' : '--';
    if (altEl) altEl.textContent = data.altitude !== 0 ? data.altitude.toFixed(1) + ' m' : '--';

    if (fixEl) {
      const fixTypes = ['Invalid', 'GPS', 'DGPS', '', 'RTK Fixed', 'RTK Float'];
      fixEl.textContent = fixTypes[data.fix_quality] || 'Unknown';

      // Color code by fix quality
      if (data.fix_quality === 4) {
        fixEl.style.color = '#4ade80'; // Green for RTK Fixed
      } else if (data.fix_quality === 5) {
        fixEl.style.color = '#fbbf24'; // Yellow for RTK Float
      } else if (data.fix_quality === 2) {
        fixEl.style.color = '#fb923c'; // Orange for DGPS
      } else if (data.fix_quality === 1) {
        fixEl.style.color = '#ef4444'; // Red for standard GPS
      } else {
        fixEl.style.color = '#a0a0a0'; // Gray for no fix
      }
    }
  }

  public dispose(): void {
    // Clean up resources when view is destroyed
    this.container.innerHTML = '';
  }
}
