import type { SensorData, RTKStatus } from './types';
import { FixQualityNames, FixQualityColors } from './types';
import { LatencyGraph } from './LatencyGraph';

export class DashboardUI {
  private latencyGraph: LatencyGraph | null = null;

  constructor() {
    // Initialize latency graph
    try {
      this.latencyGraph = new LatencyGraph('latencyGraph', 100, 120, 40);
    } catch (e) {
      console.warn('Failed to initialize latency graph:', e);
    }
  }
  public updateSensorData(data: SensorData): void {
    // Battery
    this.updateBattery(data.battery, data.voltage, data.current, data.power);

    // GPS Signal
    this.updateGPSSignal(data.gps_signal);

    // GPS Coordinates
    this.updateGPSCoords(data.latitude, data.longitude, data.altitude);

    // Satellites
    this.updateElement('satellites', data.satellites !== null ? data.satellites.toString() : '--');

    // Fix Type
    this.updateFixType(data.fix_quality !== null ? data.fix_quality : 0);

    // HDOP
    this.updateElement('hdop', data.hdop !== null ? data.hdop.toFixed(2) : '--');

    // HPE (Horizontal Position Error)
    this.updateHPE(data.hpe);

    // GPS Heading and Speed
    this.updateGPSHeading(data.gps_heading, data.gps_speed);

    // Odometry
    this.updateOdometry(
      data.odom_x,
      data.odom_y,
      data.odom_theta_deg,
      data.odom_linear_vel,
      data.odom_angular_vel
    );

    // Orientation
    this.updateOrientation(data.roll, data.pitch, data.yaw);

    // IMU Data
    if (data.accels && data.accels.length > 0) {
      const accel = data.accels[0];
      this.updateElement('accelX', accel[0].toFixed(3));
      this.updateElement('accelY', accel[1].toFixed(3));
      this.updateElement('accelZ', accel[2].toFixed(3));
    }

    if (data.gyros && data.gyros.length > 0) {
      const gyro = data.gyros[0];
      this.updateElement('gyroX', gyro[0].toFixed(2));
      this.updateElement('gyroY', gyro[1].toFixed(2));
      this.updateElement('gyroZ', gyro[2].toFixed(2));
    }

    // RPMs
    if (data.rpms && data.rpms.length > 0) {
      const rpms = data.rpms[0];
      this.updateElement('rpm0', Math.round(rpms[0]).toString());
      this.updateElement('rpm1', Math.round(rpms[1]).toString());
      this.updateElement('rpm2', Math.round(rpms[2]).toString());
      this.updateElement('rpm3', Math.round(rpms[3]).toString());
    }

    // Camera System
    if (data.camera) {
      this.updateCameraStatus(data.camera);
    }
  }

  private updateBattery(battery: number | null, voltage: number | null, current: number | null, power: number | null): void {
    if (battery !== null) {
      this.updateElement('battery', `${battery}<span class="stat-unit">%</span>`);
      const batteryBar = document.getElementById('batteryBar');
      if (batteryBar) {
        batteryBar.style.width = `${battery}%`;
        batteryBar.className = 'progress-fill';
        if (battery < 20) batteryBar.classList.add('danger');
        else if (battery < 40) batteryBar.classList.add('warning');
      }
    } else {
      this.updateElement('battery', '--');
    }

    // Update voltage, current, power
    this.updateElement('voltage', voltage !== null ? voltage.toFixed(2) : '--');
    this.updateElement('current', current !== null ? current.toFixed(2) : '--');
    this.updateElement('power', power !== null ? power.toFixed(2) : '--');
  }

  private updateGPSSignal(gpsSignal: number | null): void {
    if (gpsSignal !== null) {
      const signal = Math.round(gpsSignal);
      this.updateElement('gpsSignal', `${signal}<span class="stat-unit">%</span>`);
      const gpsBar = document.getElementById('gpsBar');
      if (gpsBar) {
        gpsBar.style.width = `${signal}%`;
        gpsBar.className = 'progress-fill';
        if (signal < 20) gpsBar.classList.add('danger');
        else if (signal < 40) gpsBar.classList.add('warning');
      }
    } else {
      this.updateElement('gpsSignal', '--');
    }
  }

  private updateGPSCoords(lat: number | null, lon: number | null, alt: number | null): void {
    const latStr = (lat !== null && lat !== 0) ? lat.toFixed(6) : '--';
    const lonStr = (lon !== null && lon !== 0) ? lon.toFixed(6) : '--';
    const altStr = alt !== null ? alt.toFixed(1) : '--';
    this.updateElement('gpsCoords', `Lat: ${latStr}<br>Lon: ${lonStr}<br>Alt: ${altStr}`);
  }

  private updateFixType(fixQuality: number): void {
    const fixType = FixQualityNames[fixQuality] || 'Unknown';
    const fixColor = FixQualityColors[fixQuality] || '#a0a0a0';
    const fixTypeEl = document.getElementById('fixType');
    if (fixTypeEl) {
      fixTypeEl.textContent = fixType;
      fixTypeEl.style.color = fixColor;
    }
  }

  private updateHPE(hpe: number | null): void {
    const hpeEl = document.getElementById('hpe');
    const hpeBar = document.getElementById('hpeBar');
    const hpeDesc = document.getElementById('hpeDescription');

    if (!hpeEl || !hpeBar || !hpeDesc) return;

    if (hpe === null) {
      hpeEl.innerHTML = '--';
      hpeDesc.textContent = 'No data';
      hpeBar.style.width = '0%';
      return;
    }

    // Format HPE based on magnitude
    if (hpe < 0.01) {
      hpeEl.innerHTML = `${(hpe * 1000).toFixed(1)}<span class="stat-unit">mm</span>`;
      hpeDesc.textContent = 'Millimeter accuracy';
    } else if (hpe < 1.0) {
      hpeEl.innerHTML = `${(hpe * 100).toFixed(1)}<span class="stat-unit">cm</span>`;
      hpeDesc.textContent = 'Centimeter accuracy';
    } else {
      hpeEl.innerHTML = `${hpe.toFixed(2)}<span class="stat-unit">m</span>`;
      hpeDesc.textContent = 'Meter accuracy';
    }

    // HPE progress bar (inverse - lower is better)
    // 0-5cm = green, 5-30cm = yellow, >30cm = red
    const hpeCm = hpe * 100;
    let hpePercent = 0;
    if (hpeCm < 5) {
      hpePercent = (hpeCm / 5) * 33;
      hpeBar.className = 'progress-fill';
    } else if (hpeCm < 30) {
      hpePercent = 33 + ((hpeCm - 5) / 25) * 33;
      hpeBar.className = 'progress-fill warning';
    } else {
      hpePercent = 66 + Math.min((hpeCm - 30) / 70, 1) * 34;
      hpeBar.className = 'progress-fill danger';
    }
    hpeBar.style.width = `${Math.min(hpePercent, 100)}%`;
  }

  private updateGPSHeading(heading: number | null, speed: number | null): void {
    // GPS heading (only accurate when moving)
    const headingStr = (heading !== null && heading > 0) ? heading.toFixed(1) + '°' : '--';
    this.updateElement('gpsHeading', headingStr);

    // GPS speed (in m/s, convert to km/h for display)
    if (speed !== null) {
      const speedKmh = speed * 3.6;
      const speedStr = speed > 0.1 ? speedKmh.toFixed(1) + ' km/h' : '--';
      this.updateElement('gpsSpeed', speedStr);
    } else {
      this.updateElement('gpsSpeed', '--');
    }
  }

  private updateOdometry(
    x: number | null,
    y: number | null,
    thetaDeg: number | null,
    linearVel: number | null,
    angularVel: number | null
  ): void {
    // Position
    this.updateElement('odomX', x !== null ? x.toFixed(2) + ' m' : '--');
    this.updateElement('odomY', y !== null ? y.toFixed(2) + ' m' : '--');
    this.updateElement('odomTheta', thetaDeg !== null ? thetaDeg.toFixed(1) + '°' : '--');

    // Velocities
    if (linearVel !== null) {
      const linearVelKmh = linearVel * 3.6; // Convert m/s to km/h
      this.updateElement('odomLinearVel', linearVelKmh.toFixed(2) + ' km/h');
    } else {
      this.updateElement('odomLinearVel', '--');
    }
    this.updateElement('odomAngularVel', angularVel !== null ? angularVel.toFixed(2) + ' rad/s' : '--');
  }

  private updateOrientation(roll: number | null, pitch: number | null, yaw: number | null): void {
    this.updateElement('roll', roll !== null ? roll.toFixed(1) + '°' : '--');
    this.updateElement('pitch', pitch !== null ? pitch.toFixed(1) + '°' : '--');
    this.updateElement('yaw', yaw !== null ? yaw.toFixed(1) + '°' : '--');
  }

  public updateConnectionStatus(connected: boolean): void {
    const statusDot = document.getElementById('statusDot');
    const statusText = document.getElementById('statusText');

    if (statusDot) {
      if (connected) {
        statusDot.classList.remove('disconnected');
      } else {
        statusDot.classList.add('disconnected');
      }
    }

    if (statusText) {
      statusText.textContent = connected ? 'Connected' : 'Reconnecting...';
    }
  }

  public updateLatency(latency: number): void {
    if (this.latencyGraph) {
      this.latencyGraph.addSample(latency);
    }
  }

  public updateRTKStatus(data: RTKStatus): void {
    const rtkCard = document.getElementById('rtkStatusCard');
    if (!rtkCard) return;

    if (data.enabled && data.connected) {
      // Show RTK status card
      rtkCard.style.display = 'block';

      // Connection status
      const connectedEl = document.getElementById('rtkConnected');
      if (connectedEl) {
        connectedEl.textContent = 'Connected';
        connectedEl.style.color = '#4ade80';
      }

      // Base station distance
      if (data.base_station_found && data.base_station_dist > 0) {
        this.updateElement('rtkDistance', data.base_station_dist.toFixed(1));

        // Base station location
        const baseLatlon = `${data.base_station_lat.toFixed(4)}°N, ${Math.abs(
          data.base_station_lon
        ).toFixed(4)}°W`;
        this.updateElement('rtkLocation', `Base: ${baseLatlon}`);
      }

      // Service name
      const serviceName = data.host.includes('geodnet')
        ? 'GeodNet'
        : data.host.includes('rtk2go')
        ? 'RTK2Go'
        : data.host;
      this.updateElement('rtkService', serviceName);
    } else if (data.enabled && !data.connected) {
      // Show disconnected status
      rtkCard.style.display = 'block';
      const connectedEl = document.getElementById('rtkConnected');
      if (connectedEl) {
        connectedEl.textContent = 'Disconnected';
        connectedEl.style.color = '#ef4444';
      }
      this.updateElement('rtkDistance', '--');
      this.updateElement('rtkLocation', data.last_error || 'Connecting...');
    } else {
      // Hide RTK card if disabled
      rtkCard.style.display = 'none';
    }
  }

  public updateLoggingStatus(status: {
    active: boolean;
    paused: boolean;
    record_count: number;
    current_file?: string;
    duration_seconds?: number;
  }): void {
    const loggingDot = document.getElementById('loggingDot');
    const loggingStatus = document.getElementById('loggingStatus');
    const loggingInfo = document.getElementById('loggingInfo');
    const recordCount = document.getElementById('recordCount');

    const startBtn = document.getElementById('logStart') as HTMLButtonElement;
    const pauseBtn = document.getElementById('logPause') as HTMLButtonElement;
    const stopBtn = document.getElementById('logStop') as HTMLButtonElement;

    if (loggingDot && loggingStatus) {
      if (status.active && !status.paused) {
        // Recording
        loggingDot.className = 'logging-dot recording';
        loggingStatus.textContent = 'Recording';
        if (startBtn) startBtn.disabled = true;
        if (pauseBtn) pauseBtn.disabled = false;
        if (stopBtn) stopBtn.disabled = false;
      } else if (status.active && status.paused) {
        // Paused
        loggingDot.className = 'logging-dot paused';
        loggingStatus.textContent = 'Paused';
        if (startBtn) startBtn.disabled = true;
        if (pauseBtn) pauseBtn.disabled = false;
        if (stopBtn) stopBtn.disabled = false;
      } else {
        // Not recording
        loggingDot.className = 'logging-dot';
        loggingStatus.textContent = 'Not Recording';
        if (startBtn) startBtn.disabled = false;
        if (pauseBtn) pauseBtn.disabled = true;
        if (stopBtn) stopBtn.disabled = true;
      }
    }

    if (recordCount) {
      recordCount.textContent = status.record_count.toLocaleString();
    }

    // Update info text with duration
    if (loggingInfo && status.active && status.duration_seconds) {
      const minutes = Math.floor(status.duration_seconds / 60);
      const seconds = Math.floor(status.duration_seconds % 60);
      const durationStr = `${minutes}:${seconds.toString().padStart(2, '0')}`;
      loggingInfo.innerHTML = `<span id="recordCount">${status.record_count.toLocaleString()}</span> records (${durationStr})`;
    } else if (loggingInfo && !status.active) {
      loggingInfo.innerHTML = `<span id="recordCount">0</span> records`;
    }
  }

  public updateCameraStatus(camera: import('./types').CameraStatusSummary): void {
    const daemonStatus = document.getElementById('cameraDaemonStatus');
    const activeStreams = document.getElementById('cameraActiveStreams');
    const clients = document.getElementById('cameraClients');
    const dataRate = document.getElementById('cameraDataRate');

    // Daemon status
    if (daemonStatus) {
      if (camera.daemon_running) {
        daemonStatus.textContent = 'Online';
        daemonStatus.style.color = '#4ade80';
      } else {
        daemonStatus.textContent = 'Offline';
        daemonStatus.style.color = '#ef4444';
      }
    }

    // Active streams
    if (activeStreams) {
      activeStreams.textContent = camera.active_streams.toString();
    }

    // Total clients
    if (clients) {
      clients.textContent = camera.total_clients.toString();
    }

    // Calculate total data rate (backend already filters out streams with no clients)
    if (dataRate && camera.streams) {
      let totalRate = 0;
      camera.streams.forEach((stream) => {
        if (stream.data_rate_kbps) {
          totalRate += stream.data_rate_kbps;
        }
      });

      // Format data rate
      if (totalRate === 0) {
        dataRate.textContent = '--';
      } else if (totalRate < 1000) {
        dataRate.textContent = `${totalRate.toFixed(0)} kbps`;
      } else {
        dataRate.textContent = `${(totalRate / 1000).toFixed(2)} Mbps`;
      }
    }
  }

  private updateElement(id: string, content: string): void {
    const el = document.getElementById(id);
    if (el) {
      el.innerHTML = content;
    }
  }
}
