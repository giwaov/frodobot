import './styles/calibration.css';
import type { SensorData } from './types';

interface MagSample {
  x: number;
  y: number;
  z: number;
}

class CalibrationTool {
  private ws: WebSocket | null = null;
  private connected = false;
  private magCalibrating = false;
  private magSamples: MagSample[] = [];
  private magBiasX = 0;
  private magBiasY = 0;
  private magBiasZ = 0;
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;

  constructor() {
    const canvas = document.getElementById('mag-canvas') as HTMLCanvasElement;
    const ctx = canvas.getContext('2d');
    if (!canvas || !ctx) {
      throw new Error('Canvas not found');
    }
    this.canvas = canvas;
    this.ctx = ctx;
    this.drawMagSamples();
    this.log('Calibration tool ready. Connect to robot to begin.');
  }

  public switchTab(tab: string) {
    document.querySelectorAll('.cal-tab').forEach(t => t.classList.remove('active'));
    document.querySelectorAll('.cal-tab-content').forEach(t => t.classList.remove('active'));

    if (tab === 'mag') {
      document.querySelectorAll('.cal-tab')[0].classList.add('active');
      document.getElementById('mag-tab')?.classList.add('active');
    } else {
      document.querySelectorAll('.cal-tab')[1].classList.add('active');
      document.getElementById('imu-tab')?.classList.add('active');
    }
    this.log(`Switched to ${tab === 'mag' ? 'Magnetometer' : 'IMU'} tab`);
  }

  private log(message: string, className = '') {
    const logDiv = document.getElementById('log');
    if (!logDiv) return;
    const timestamp = new Date().toLocaleTimeString();
    const entry = document.createElement('div');
    entry.className = className;
    entry.textContent = `[${timestamp}] ${message}`;
    logDiv.appendChild(entry);
    logDiv.scrollTop = logDiv.scrollHeight;
  }

  private updateConnectionStatus(message: string, isConnected: boolean) {
    const statusDiv = document.getElementById('connection-status');
    if (statusDiv) {
      statusDiv.textContent = message;
      statusDiv.className = `cal-status ${isConnected ? 'connected' : 'disconnected'}`;
    }
    this.connected = isConnected;

    const magStartBtn = document.getElementById('mag-start-btn') as HTMLButtonElement;
    const imuStartBtn = document.getElementById('imu-start-btn') as HTMLButtonElement;
    if (magStartBtn) magStartBtn.disabled = !isConnected;
    if (imuStartBtn) imuStartBtn.disabled = !isConnected;
  }

  public connect() {
    const urlInput = document.getElementById('ws-url') as HTMLInputElement;
    const url = urlInput?.value || 'ws://10.227.1.117:3000/ws?hz=25';
    this.log(`Connecting to ${url}...`);

    try {
      this.ws = new WebSocket(url);

      this.ws.onopen = () => {
        this.log('✓ Connected to robot', 'cal-success');
        this.updateConnectionStatus('Connected', true);
      };

      this.ws.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          if (data.success !== undefined) {
            if (data.success) {
              this.log(`✓ ${data.message}`, 'cal-success');
            } else {
              this.log(`✗ ${data.error}`, 'cal-error');
            }
          } else {
            this.handleTelemetry(data);
          }
        } catch (e) {
          this.log(`Parse error: ${(e as Error).message}`, 'cal-error');
        }
      };

      this.ws.onerror = () => {
        this.log(`WebSocket error`, 'cal-error');
        this.updateConnectionStatus('Error', false);
      };

      this.ws.onclose = () => {
        this.log('✗ Disconnected from robot', 'cal-error');
        this.updateConnectionStatus('Disconnected', false);
      };
    } catch (e) {
      this.log(`Connection error: ${(e as Error).message}`, 'cal-error');
      this.updateConnectionStatus('Error', false);
    }
  }

  public disconnect() {
    if (this.ws) {
      this.ws.close();
      this.ws = null;
      this.log('Disconnecting...');
    }
  }

  private handleTelemetry(data: SensorData) {
    const headingEl = document.getElementById('current-heading');
    if (headingEl && data.yaw) {
      headingEl.textContent = Math.round(data.yaw) + '°';
    }

    if (data.accels && data.accels.length > 0) {
      const [ax, ay, az] = data.accels[0];
      this.updateElement('imu-acc-x', ax.toFixed(2) + 'g');
      this.updateElement('imu-acc-y', ay.toFixed(2) + 'g');
      this.updateElement('imu-acc-z', az.toFixed(2) + 'g');
    }

    if (data.gyros && data.gyros.length > 0) {
      const [gx, gy, gz] = data.gyros[0];
      this.updateElement('imu-gyro-x', gx.toFixed(1) + '°/s');
      this.updateElement('imu-gyro-y', gy.toFixed(1) + '°/s');
      this.updateElement('imu-gyro-z', gz.toFixed(1) + '°/s');
    }

    if (this.magCalibrating && data.mags && data.mags.length > 0) {
      const [mx, my, mz] = data.mags[0];
      this.magSamples.push({ x: mx, y: my, z: mz });
      this.updateElement('mag-sample-count', this.magSamples.length.toString());
      if (this.magSamples.length % 10 === 0) {
        this.drawMagSamples();
      }
    }
  }

  private sendCommand(type: string, data: any = {}) {
    if (!this.connected || !this.ws) {
      this.log('Not connected!', 'cal-error');
      return false;
    }

    const command = { type, data };
    try {
      this.ws.send(JSON.stringify(command));
      this.log(`→ Sent command: ${type}`);
      return true;
    } catch (e) {
      this.log(`Send error: ${(e as Error).message}`, 'cal-error');
      return false;
    }
  }

  public startMagCalibration() {
    if (this.sendCommand('mag_start')) {
      this.magCalibrating = true;
      this.magSamples = [];
      const statusDiv = document.getElementById('connection-status');
      if (statusDiv) {
        statusDiv.className = 'cal-status calibrating';
        statusDiv.textContent = 'Calibrating MAG - Rotate robot in all directions';
      }
      const startBtn = document.getElementById('mag-start-btn') as HTMLButtonElement;
      const stopBtn = document.getElementById('mag-stop-btn') as HTMLButtonElement;
      if (startBtn) startBtn.disabled = true;
      if (stopBtn) stopBtn.disabled = false;
      this.log('Started magnetometer calibration', 'cal-warning');
    }
  }

  public stopMagCalibration() {
    if (this.sendCommand('mag_end')) {
      this.magCalibrating = false;
      const stopBtn = document.getElementById('mag-stop-btn') as HTMLButtonElement;
      if (stopBtn) stopBtn.disabled = true;
      this.updateConnectionStatus('Connected - Processing calibration', true);
      this.log('Stopped mag calibration', 'cal-success');
      this.calculateMagCalibration();
    }
  }

  private calculateMagCalibration() {
    if (this.magSamples.length < 50) {
      this.log(`Warning: Only ${this.magSamples.length} samples. Need at least 50.`, 'cal-warning');
      return;
    }

    let sumX = 0, sumY = 0, sumZ = 0;
    for (const s of this.magSamples) {
      sumX += s.x;
      sumY += s.y;
      sumZ += s.z;
    }

    this.magBiasX = Math.round(sumX / this.magSamples.length);
    this.magBiasY = Math.round(sumY / this.magSamples.length);
    this.magBiasZ = Math.round(sumZ / this.magSamples.length);

    const distances = this.magSamples.map(s => {
      const dx = s.x - this.magBiasX;
      const dy = s.y - this.magBiasY;
      const dz = s.z - this.magBiasZ;
      return Math.sqrt(dx * dx + dy * dy + dz * dz);
    });

    const avgDist = distances.reduce((a, b) => a + b, 0) / distances.length;
    const variance = distances.reduce((sum, d) => sum + Math.pow(d - avgDist, 2), 0) / distances.length;
    const stdDev = Math.sqrt(variance);
    const quality = Math.max(0, 100 - (stdDev / avgDist * 100));

    this.updateElement('mag-sphere-quality', quality.toFixed(0) + '%');

    const resultsDiv = document.getElementById('mag-results');
    if (resultsDiv) {
      resultsDiv.innerHTML = `
        <p><strong>Magnetometer Calibration Complete!</strong></p>
        <p>Samples: <span class="cal-success">${this.magSamples.length}</span></p>
        <p>Quality: <span class="${quality > 70 ? 'cal-success' : 'cal-warning'}">${quality.toFixed(1)}%</span></p>
        <p><strong>Bias Offsets:</strong></p>
        <p>X: ${this.magBiasX} µT | Y: ${this.magBiasY} µT | Z: ${this.magBiasZ} µT</p>
        <p class="cal-warning">Click "Apply to Robot" to save these values.</p>
      `;
    }

    const applyBtn = document.getElementById('mag-apply-btn') as HTMLButtonElement;
    if (applyBtn) applyBtn.disabled = false;
    this.drawMagSamples();
    this.log(`Calculated: X=${this.magBiasX}, Y=${this.magBiasY}, Z=${this.magBiasZ}`, 'cal-success');
  }

  public applyMagCalibration() {
    const data = {
      magBiasX: this.magBiasX & 0xFFFF,
      magBiasY: this.magBiasY & 0xFFFF,
      magBiasZ: this.magBiasZ & 0xFFFF
    };

    if (this.sendCommand('mag_write', data)) {
      this.log(`Applied mag calibration`, 'cal-success');
      const applyBtn = document.getElementById('mag-apply-btn') as HTMLButtonElement;
      if (applyBtn) applyBtn.disabled = true;
    }
  }

  public clearMagSamples() {
    this.magSamples = [];
    this.magBiasX = this.magBiasY = this.magBiasZ = 0;
    this.updateElement('mag-sample-count', '0');
    this.updateElement('mag-sphere-quality', '-');
    const resultsDiv = document.getElementById('mag-results');
    if (resultsDiv) resultsDiv.innerHTML = 'No calibration data yet.';
    const applyBtn = document.getElementById('mag-apply-btn') as HTMLButtonElement;
    if (applyBtn) applyBtn.disabled = true;
    this.drawMagSamples();
    this.log('Cleared all samples');
  }

  public startIMUCalibration() {
    if (this.sendCommand('imu_start')) {
      const statusDiv = document.getElementById('connection-status');
      if (statusDiv) {
        statusDiv.className = 'cal-status calibrating';
        statusDiv.textContent = 'Calibrating IMU - Keep robot still';
      }
      const startBtn = document.getElementById('imu-start-btn') as HTMLButtonElement;
      const stopBtn = document.getElementById('imu-stop-btn') as HTMLButtonElement;
      if (startBtn) startBtn.disabled = true;
      if (stopBtn) stopBtn.disabled = false;
      this.log('Started IMU calibration', 'cal-warning');
    }
  }

  public stopIMUCalibration() {
    if (this.sendCommand('imu_end')) {
      const stopBtn = document.getElementById('imu-stop-btn') as HTMLButtonElement;
      if (stopBtn) stopBtn.disabled = true;
      this.updateConnectionStatus('Connected - Waiting for IMU data', true);
      this.log('Stopped IMU calibration', 'cal-success');
    }
  }

  public clearLog() {
    const logDiv = document.getElementById('log');
    if (logDiv) logDiv.innerHTML = '';
  }

  private drawMagSamples() {
    this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);

    if (this.magSamples.length === 0) {
      this.ctx.fillStyle = '#003300';
      this.ctx.font = '20px monospace';
      this.ctx.textAlign = 'center';
      this.ctx.fillText('No samples collected yet', this.canvas.width / 2, this.canvas.height / 2);
      return;
    }

    let minX = Infinity, maxX = -Infinity;
    let minY = Infinity, maxY = -Infinity;
    let minZ = Infinity, maxZ = -Infinity;

    for (const s of this.magSamples) {
      minX = Math.min(minX, s.x);
      maxX = Math.max(maxX, s.x);
      minY = Math.min(minY, s.y);
      maxY = Math.max(maxY, s.y);
      minZ = Math.min(minZ, s.z);
      maxZ = Math.max(maxZ, s.z);
    }

    const maxRange = Math.max(maxX - minX, maxY - minY, maxZ - minZ);
    const centerX = this.canvas.width / 2;
    const centerY = this.canvas.height / 2;
    const scale = Math.min(this.canvas.width, this.canvas.height) * 0.4 / maxRange;

    for (const s of this.magSamples) {
      const x = centerX + (s.x - (minX + maxX) / 2) * scale;
      const y = centerY - (s.y - (minY + maxY) / 2) * scale;
      const zNorm = (s.z - minZ) / (maxRange || 1);
      const r = Math.floor(255 * zNorm);
      const b = Math.floor(255 * (1 - zNorm));
      this.ctx.fillStyle = `rgb(${r}, 100, ${b})`;
      this.ctx.fillRect(x - 1, y - 1, 3, 3);
    }

    if (this.magBiasX || this.magBiasY || this.magBiasZ) {
      const cx = centerX + (this.magBiasX - (minX + maxX) / 2) * scale;
      const cy = centerY - (this.magBiasY - (minY + maxY) / 2) * scale;
      this.ctx.strokeStyle = '#ffff00';
      this.ctx.lineWidth = 2;
      this.ctx.beginPath();
      this.ctx.arc(cx, cy, 10, 0, 2 * Math.PI);
      this.ctx.stroke();
    }
  }

  private updateElement(id: string, content: string) {
    const el = document.getElementById(id);
    if (el) el.textContent = content;
  }
}

// Initialize calibration tool
const calibrationApp = new CalibrationTool();
(window as any).calibrationApp = calibrationApp;
