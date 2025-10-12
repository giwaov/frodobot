import * as L from 'leaflet';
import { View } from '../View';
import { SensorData } from '../../types';
import { RoverMarker } from './markers/RoverMarker';
import { BaseStationMarker } from './markers/BaseStationMarker';
import { GPSTrack } from './markers/GPSTrack';
import { GridLayer } from './GridLayer';
import 'leaflet/dist/leaflet.css';

/**
 * Map view showing GPS position, rover location, and RTK base station
 */
export class MapView implements View {
  private container: HTMLElement;
  private map: L.Map | null = null;
  private roverMarker: RoverMarker | null = null;
  private baseStationMarker: BaseStationMarker | null = null;
  private gpsTrack: GPSTrack | null = null;
  private gridLayer: GridLayer | null = null;
  private isActive = false;
  private hasInitialPosition = false;
  private mapInitialized = false;

  constructor(container: HTMLElement) {
    this.container = container;
  }

  /**
   * Initialize the Leaflet map
   */
  private initMap(lat: number, lon: number): void {
    if (this.mapInitialized) return;

    // Create map centered on rover position
    this.map = L.map(this.container, {
      center: [lat, lon],
      zoom: 20,
      zoomControl: true,
      maxZoom: 30, // Allow very close zoom for precise track inspection
    });

    // Add OpenStreetMap tiles
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
      attribution: '© OpenStreetMap contributors',
      maxZoom: 30,
      maxNativeZoom: 19, // OSM tiles only go to 19, but we'll scale them
    }).addTo(this.map);

    // Add scale control (bottom left, shows both metric and imperial)
    L.control.scale({
      imperial: true,
      metric: true,
      maxWidth: 200,
      position: 'bottomleft'
    }).addTo(this.map);

    // Add coordinate grid layer
    this.gridLayer = new GridLayer();
    this.gridLayer.addTo(this.map);

    // Initialize markers
    this.roverMarker = new RoverMarker(this.map, lat, lon);
    this.baseStationMarker = new BaseStationMarker(this.map);
    this.gpsTrack = new GPSTrack(this.map);

    // Add map controls layer
    this.addCustomControls();

    this.mapInitialized = true;
    console.log('Map initialized at', lat, lon);
  }

  /**
   * Add custom controls to the map
   */
  private addCustomControls(): void {
    if (!this.map) return;

    // Create custom control for track management
    const TrackControl = L.Control.extend({
      options: {
        position: 'topright',
      },

      onAdd: () => {
        const container = L.DomUtil.create('div', 'leaflet-bar leaflet-control leaflet-control-custom');

        container.innerHTML = `
          <div style="background: white; padding: 10px; border-radius: 4px;">
            <button id="clearTrackBtn" style="
              padding: 5px 10px;
              background: #ef4444;
              color: white;
              border: none;
              border-radius: 4px;
              cursor: pointer;
              font-size: 12px;
            ">Clear Track</button>
            <button id="fitTrackBtn" style="
              padding: 5px 10px;
              background: #667eea;
              color: white;
              border: none;
              border-radius: 4px;
              cursor: pointer;
              font-size: 12px;
              margin-left: 5px;
            ">Fit Track</button>
            <div style="margin-top: 5px; font-size: 11px; color: #666;">
              Points: <span id="trackPointCount">0</span>
            </div>
          </div>
        `;

        // Prevent map interaction when clicking controls
        L.DomEvent.disableClickPropagation(container);

        return container;
      },
    });

    this.map.addControl(new TrackControl());

    // Setup button handlers
    setTimeout(() => {
      const clearBtn = document.getElementById('clearTrackBtn');
      const fitBtn = document.getElementById('fitTrackBtn');

      if (clearBtn) {
        clearBtn.addEventListener('click', () => {
          if (this.gpsTrack) {
            this.gpsTrack.clear();
            this.updateTrackPointCount();
          }
        });
      }

      if (fitBtn) {
        fitBtn.addEventListener('click', () => {
          if (this.gpsTrack && this.gpsTrack.getPointCount() > 0) {
            this.gpsTrack.fitBounds();
          }
        });
      }
    }, 0);
  }

  /**
   * Update track point count display
   */
  private updateTrackPointCount(): void {
    const countEl = document.getElementById('trackPointCount');
    if (countEl && this.gpsTrack) {
      countEl.textContent = this.gpsTrack.getPointCount().toString();
    }
  }

  /**
   * Update base station marker from RTK status
   */
  private async updateBaseStation(): Promise<void> {
    if (!this.map || !this.baseStationMarker) return;

    try {
      const response = await fetch('/api/rtk-status');
      const data = await response.json();

      if (data.base_station_found && data.base_station_lat && data.base_station_lon) {
        this.baseStationMarker.show(
          data.base_station_lat,
          data.base_station_lon,
          {
            id: data.base_station_id,
            distance: data.base_station_dist,
          }
        );
      } else {
        this.baseStationMarker.hide();
      }
    } catch (error) {
      console.error('Failed to fetch RTK status:', error);
    }
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';

    // Invalidate map size if already initialized
    if (this.map) {
      setTimeout(() => {
        this.map?.invalidateSize();
      }, 100);
    }

    // Start base station updates
    this.updateBaseStation();
    const interval = setInterval(() => {
      if (!this.isActive) {
        clearInterval(interval);
        return;
      }
      this.updateBaseStation();
    }, 5000);
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  public onDataUpdate(data: SensorData): void {
    if (!this.isActive) {
      console.log('[MapView] Not active, skipping update');
      return;
    }

    // Check if we have valid GPS data
    if (data.latitude === 0 && data.longitude === 0) {
      console.log('[MapView] Invalid GPS data (0,0)');
      return;
    }

    console.log('[MapView] Update:', {
      lat: data.latitude,
      lon: data.longitude,
      yaw: data.yaw,
      fix: data.fix_quality
    });

    // Initialize map on first valid position
    if (!this.mapInitialized) {
      this.initMap(data.latitude, data.longitude);
      this.hasInitialPosition = true;
    }

    // Update rover marker
    if (this.roverMarker && data.latitude && data.longitude) {
      this.roverMarker.update(data.latitude, data.longitude, data.yaw);

      // Update popup with current info
      const fixTypes = ['Invalid', 'GPS', 'DGPS', 'PPS', 'RTK Fixed', 'RTK Float'];
      const fixType = fixTypes[data.fix_quality] || 'Unknown';

      this.roverMarker.updatePopup(`
        <b>Rover Position</b><br>
        Lat: ${data.latitude.toFixed(6)}°<br>
        Lon: ${data.longitude.toFixed(6)}°<br>
        Alt: ${data.altitude.toFixed(1)} m<br>
        Fix: ${fixType}<br>
        Satellites: ${data.satellites}<br>
        Heading: ${data.yaw.toFixed(1)}°
      `);
    }

    // Add point to GPS track
    if (this.gpsTrack) {
      console.log('[MapView] Adding GPS point:', data.latitude, data.longitude);
      this.gpsTrack.addPoint(data.latitude, data.longitude, data.fix_quality);
      this.updateTrackPointCount();
    }

    // Center map on rover on first position (optional, can be removed if you want static view)
    if (this.hasInitialPosition && this.map) {
      this.hasInitialPosition = false;
      this.map.setView([data.latitude, data.longitude], 16);
    }
  }

  public dispose(): void {
    if (this.gridLayer && this.map) {
      this.map.removeLayer(this.gridLayer);
      this.gridLayer = null;
    }
    if (this.map) {
      this.map.remove();
      this.map = null;
    }
    this.roverMarker = null;
    this.baseStationMarker = null;
    this.gpsTrack = null;
    this.mapInitialized = false;
  }

  // Debug methods
  public getGPSTrack(): GPSTrack | null {
    return this.gpsTrack;
  }

  public getMap(): L.Map | null {
    return this.map;
  }
}
