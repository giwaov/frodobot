import { Scene3D } from './scene3d';
import { WebSocketConnection } from './websocket';
import { DashboardUI } from './ui';
import type { SensorData, RTKStatus, YawOffsetResponse } from './types';
import './styles.css';

class Dashboard {
  private scene3d: Scene3D;
  private wsConnection: WebSocketConnection;
  private ui: DashboardUI;
  private yawOffset = 0;

  constructor() {
    // Initialize 3D scene
    const canvas = document.getElementById('canvas3d') as HTMLCanvasElement;
    this.scene3d = new Scene3D(canvas);

    // Initialize UI
    this.ui = new DashboardUI();

    // Initialize WebSocket connection
    this.wsConnection = new WebSocketConnection(
      10, // Default 10Hz
      (data) => this.handleSensorData(data),
      (connected) => this.ui.updateConnectionStatus(connected)
    );

    // Setup controls
    this.setupControls();

    // Load yaw offset from server
    this.loadYawOffset();

    // Start WebSocket connection
    this.wsConnection.connect();

    // Start RTK status updates
    this.updateRTKStatus();
    setInterval(() => this.updateRTKStatus(), 5000);
  }

  private handleSensorData(data: SensorData): void {
    // Update UI
    this.ui.updateSensorData(data);

    // Update 3D scene
    if (
      data.roll !== undefined &&
      data.pitch !== undefined &&
      data.yaw !== undefined
    ) {
      this.scene3d.updateOrientation(
        data.roll,
        data.pitch,
        data.yaw,
        this.yawOffset
      );
    }
  }

  private setupControls(): void {
    // Hz slider control
    const hzSlider = document.getElementById('hzSlider') as HTMLInputElement;
    const hzValue = document.getElementById('hzValue');

    if (hzSlider && hzValue) {
      hzSlider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        hzValue.textContent = target.value;
      });

      hzSlider.addEventListener('change', (e) => {
        const target = e.target as HTMLInputElement;
        const hz = parseInt(target.value);
        this.wsConnection.updateHz(hz);
      });
    }

    // Yaw offset slider control
    const yawOffsetSlider = document.getElementById('yawOffsetSlider') as HTMLInputElement;
    const yawOffsetValueSpan = document.getElementById('yawOffsetValue');

    if (yawOffsetSlider && yawOffsetValueSpan) {
      yawOffsetSlider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        this.yawOffset = parseInt(target.value);
        yawOffsetValueSpan.textContent = this.yawOffset.toString();
      });

      yawOffsetSlider.addEventListener('change', (e) => {
        const target = e.target as HTMLInputElement;
        const newOffset = parseInt(target.value);
        this.saveYawOffset(newOffset);
      });
    }
  }

  private async loadYawOffset(): Promise<void> {
    try {
      const response = await fetch('/api/yaw-offset');
      const data: YawOffsetResponse = await response.json();
      this.yawOffset = data.yaw_offset;

      const yawOffsetSlider = document.getElementById('yawOffsetSlider') as HTMLInputElement;
      const yawOffsetValueSpan = document.getElementById('yawOffsetValue');

      if (yawOffsetSlider) {
        yawOffsetSlider.value = this.yawOffset.toString();
      }
      if (yawOffsetValueSpan) {
        yawOffsetValueSpan.textContent = this.yawOffset.toString();
      }

      console.log('Loaded yaw offset:', this.yawOffset);
    } catch (error) {
      console.error('Failed to load yaw offset:', error);
    }
  }

  private async saveYawOffset(offset: number): Promise<void> {
    try {
      const response = await fetch('/api/yaw-offset', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ yaw_offset: offset }),
      });

      const data: YawOffsetResponse = await response.json();
      if (data.success) {
        console.log('Yaw offset saved:', data.yaw_offset);
      } else {
        console.error('Failed to save yaw offset:', data.error);
      }
    } catch (error) {
      console.error('Error saving yaw offset:', error);
    }
  }

  private async updateRTKStatus(): Promise<void> {
    try {
      const response = await fetch('/api/rtk-status');
      const data: RTKStatus = await response.json();
      this.ui.updateRTKStatus(data);
    } catch (error) {
      console.error('Failed to fetch RTK status:', error);
    }
  }
}

// Initialize dashboard when DOM is ready
if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => new Dashboard());
} else {
  new Dashboard();
}
