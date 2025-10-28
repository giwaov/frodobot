import { ViewManager } from './views/ViewManager';
import { ThreeView } from './views/ThreeView';
import { MapView } from './views/MapView';
import { CameraView } from './views/CameraView/CameraView';
import { PlotView } from './views/PlotView';
import { LogView } from './views/LogView';
import { CommsView } from './views/CommsView';
import { WebSocketConnection } from './websocket';
import { DashboardUI } from './ui';
import type { SensorData, OrientationOffsets, OrientationOffsetResponse, ConnectionProfile } from './types';
import { ConnectionManager, autoDetectConnection, getApiUrl } from './services/ConnectionManager';
import { ConnectionStatusBar } from './components/ConnectionStatusBar';
import { ConnectionManagerModal } from './components/ConnectionManagerModal';
import { ConnectionProfileForm } from './components/ConnectionProfileForm';
import './styles.css';

class Dashboard {
  private viewManager: ViewManager;
  private threeView: ThreeView;
  private mapView: MapView;
  private cameraView: CameraView;
  private plotView: PlotView;
  private logView: LogView;
  private commsView: CommsView;
  private wsConnection: WebSocketConnection | null = null;
  private ui: DashboardUI;
  private orientationOffsets: OrientationOffsets = { roll: 0, pitch: 0, yaw: 0 };
  private latestSensorData: SensorData | null = null;
  private connectionManager: ConnectionManager;
  private connectionStatusBar: ConnectionStatusBar;
  private connectionManagerModal: ConnectionManagerModal;
  private connectionProfileForm: ConnectionProfileForm;

  constructor() {
    // Initialize view manager
    this.viewManager = new ViewManager();

    // Initialize 3D view
    const canvas = document.getElementById('canvas3d') as HTMLCanvasElement;
    this.threeView = new ThreeView(canvas);
    this.viewManager.registerView('3d', this.threeView);

    // Initialize map view
    const mapContainer = document.getElementById('mapView') as HTMLElement;
    this.mapView = new MapView(mapContainer);
    this.viewManager.registerView('map', this.mapView);

    // Initialize camera view
    const cameraContainer = document.getElementById('cameraView') as HTMLElement;
    this.cameraView = new CameraView(cameraContainer);
    this.viewManager.registerView('camera', this.cameraView);

    // Initialize plot view
    const plotContainer = document.getElementById('plotView') as HTMLElement;
    this.plotView = new PlotView(plotContainer);
    this.viewManager.registerView('plots', this.plotView);

    // Initialize log view
    const logContainer = document.getElementById('logView') as HTMLElement;
    this.logView = new LogView(logContainer);
    this.viewManager.registerView('logs', this.logView);

    // Initialize comms view
    const commsContainer = document.getElementById('commsView') as HTMLElement;
    this.commsView = new CommsView(commsContainer);
    this.viewManager.registerView('comms', this.commsView);

    // Expose for debugging
    (window as any).dashboard = this;

    // Set default view
    this.viewManager.switchToView('3d');

    // Setup view tab switching
    this.setupViewTabs();

    // Initialize UI
    this.ui = new DashboardUI();

    // Initialize connection manager
    this.connectionManager = new ConnectionManager();

    // Initialize connection UI components
    const statusBarContainer = document.getElementById('connectionStatusBar') as HTMLElement;
    const modalsContainer = document.getElementById('connectionModals') as HTMLElement;

    this.connectionStatusBar = new ConnectionStatusBar(
      statusBarContainer,
      () => this.openConnectionManager(),
      () => this.openConnectionManager(),
      () => this.disconnectFromRover()
    );

    this.connectionManagerModal = new ConnectionManagerModal(
      modalsContainer,
      this.connectionManager,
      this.connectionManager.getConnectionState(),
      {
        onConnect: (profileId) => this.connectToProfile(profileId),
        onDisconnect: () => this.disconnectFromRover(),
        onEdit: (profile) => this.editConnectionProfile(profile),
        onAdd: () => this.addConnectionProfile(),
      }
    );

    this.connectionProfileForm = new ConnectionProfileForm(
      modalsContainer,
      this.connectionManager,
      {
        onSave: (profile) => this.handleProfileSaved(profile),
        onCancel: () => {
          // Show connection manager again after cancel
          this.connectionManagerModal.show();
        },
      }
    );

    // Listen to connection state changes
    this.connectionManager.onStatusChange((state) => {
      this.connectionStatusBar.updateState(state);
      this.connectionManagerModal.updateState(state);
    });

    // Setup controls
    this.setupControls();

    // Setup motor controls
    this.setupMotorControls();

    // Setup lights and audio controls
    this.setupLightsAndAudio();

    // Setup logging controls
    this.setupLoggingControls();

    // Setup camera controls
    this.setupCameraControls();

    // Initialize connection (auto-detect or auto-connect)
    this.initializeConnection();
  }

  private setupViewTabs(): void {
    const tabs = document.querySelectorAll('.view-tab');
    tabs.forEach((tab) => {
      tab.addEventListener('click', () => {
        const viewId = tab.getAttribute('data-view');
        if (viewId) {
          // Update active tab
          tabs.forEach((t) => t.classList.remove('active'));
          tab.classList.add('active');

          // Switch view
          this.viewManager.switchToView(viewId);
        }
      });
    });
  }

  private handleSensorData(data: SensorData): void {
    // Store latest sensor data for auto-level feature
    this.latestSensorData = data;

    // Update UI
    this.ui.updateSensorData(data);

    // Update RTK status from WebSocket data (if available)
    if (data.rtk) {
      this.ui.updateRTKStatus(data.rtk);
    }

    // Update logging status from WebSocket data (if available)
    if (data.log) {
      this.updateLoggingStatusDisplay(data.log);
    }

    // Update active view with new data
    this.viewManager.updateData(data);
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
        if (this.wsConnection) {
          this.wsConnection.updateHz(hz);
        }
      });
    }

    // Roll offset slider control
    this.setupOffsetSlider('rollOffsetSlider', 'rollOffsetValue', 'roll');

    // Pitch offset slider control
    this.setupOffsetSlider('pitchOffsetSlider', 'pitchOffsetValue', 'pitch');

    // Yaw offset slider control
    this.setupOffsetSlider('yawOffsetSlider', 'yawOffsetValue', 'yaw');

    // Auto-Level button
    const autoLevelBtn = document.getElementById('autoLevelBtn');
    if (autoLevelBtn) {
      autoLevelBtn.addEventListener('click', () => this.autoLevel());
    }
  }

  private setupOffsetSlider(sliderId: string, valueId: string, axis: 'roll' | 'pitch' | 'yaw'): void {
    const slider = document.getElementById(sliderId) as HTMLInputElement;
    const valueSpan = document.getElementById(valueId);

    if (slider && valueSpan) {
      slider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        const value = parseFloat(target.value);
        this.orientationOffsets[axis] = value;
        valueSpan.textContent = value.toFixed(1);

        // Update ThreeView with new yaw offset
        if (axis === 'yaw') {
          this.threeView.setYawOffset(value);
        }
      });

      slider.addEventListener('change', () => {
        this.saveOrientationOffsets();
      });
    }
  }

  private async loadOrientationOffsets(): Promise<void> {
    try {
      const response = await fetch(this.getApiUrl('/api/orientation-offset'));
      const data: OrientationOffsetResponse = await response.json();
      this.orientationOffsets = { roll: data.roll, pitch: data.pitch, yaw: data.yaw };

      // Update all sliders
      this.updateOffsetSlider('rollOffsetSlider', 'rollOffsetValue', data.roll);
      this.updateOffsetSlider('pitchOffsetSlider', 'pitchOffsetValue', data.pitch);
      this.updateOffsetSlider('yawOffsetSlider', 'yawOffsetValue', data.yaw);

      // Set initial yaw offset in ThreeView
      this.threeView.setYawOffset(data.yaw);

      console.log('Loaded orientation offsets:', this.orientationOffsets);
    } catch (error) {
      console.error('Failed to load orientation offsets:', error);
    }
  }

  private updateOffsetSlider(sliderId: string, valueId: string, value: number): void {
    const slider = document.getElementById(sliderId) as HTMLInputElement;
    const valueSpan = document.getElementById(valueId);

    if (slider) {
      slider.value = value.toString();
    }
    if (valueSpan) {
      valueSpan.textContent = value.toFixed(1);
    }
  }

  private async saveOrientationOffsets(): Promise<void> {
    try {
      const response = await fetch(this.getApiUrl('/api/orientation-offset'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(this.orientationOffsets),
      });

      const data: OrientationOffsetResponse = await response.json();
      if (data.success) {
        console.log('Orientation offsets saved:', data);
      } else {
        console.error('Failed to save orientation offsets:', data.error);
      }
    } catch (error) {
      console.error('Failed to save orientation offsets:', error);
    }
  }

  private async autoLevel(): Promise<void> {
    if (!this.latestSensorData) {
      alert('No sensor data available yet. Please wait for connection.');
      return;
    }

    // Use negative of current roll/pitch to zero them out
    const newOffsets: OrientationOffsets = {
      roll: -this.latestSensorData.roll,
      pitch: -this.latestSensorData.pitch,
      yaw: this.orientationOffsets.yaw, // Keep current yaw offset
    };

    this.orientationOffsets = newOffsets;

    // Update all sliders
    this.updateOffsetSlider('rollOffsetSlider', 'rollOffsetValue', newOffsets.roll);
    this.updateOffsetSlider('pitchOffsetSlider', 'pitchOffsetValue', newOffsets.pitch);
    this.updateOffsetSlider('yawOffsetSlider', 'yawOffsetValue', newOffsets.yaw);

    // Save to server
    await this.saveOrientationOffsets();

    console.log('Auto-leveled! New offsets:', newOffsets);
    alert(`Auto-Level Complete!\nRoll offset: ${newOffsets.roll.toFixed(1)}°\nPitch offset: ${newOffsets.pitch.toFixed(1)}°`);
  }

  private setupMotorControls(): void {
    // Get slider elements
    const speedSlider = document.getElementById('motorSpeedSlider') as HTMLInputElement;
    const speedValue = document.getElementById('motorSpeedValue');
    const angularSlider = document.getElementById('motorAngularSlider') as HTMLInputElement;
    const angularValue = document.getElementById('motorAngularValue');

    // Update speed value display
    if (speedSlider && speedValue) {
      speedSlider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        speedValue.textContent = target.value;
      });
    }

    // Update angular value display
    if (angularSlider && angularValue) {
      angularSlider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        angularValue.textContent = target.value;
      });
    }

    // Send button
    const sendBtn = document.getElementById('motorSend');
    if (sendBtn) {
      sendBtn.addEventListener('click', () => {
        const speed = parseInt(speedSlider.value);
        const angular = parseInt(angularSlider.value);
        this.sendMotorCommand(speed, angular);
      });
    }

    // Forward button
    const forwardBtn = document.getElementById('motorForward');
    if (forwardBtn) {
      forwardBtn.addEventListener('click', () => {
        this.sendMotorCommand(30, 0);
        speedSlider.value = '30';
        angularSlider.value = '0';
        if (speedValue) speedValue.textContent = '30';
        if (angularValue) angularValue.textContent = '0';
      });
    }

    // Backward button
    const backwardBtn = document.getElementById('motorBackward');
    if (backwardBtn) {
      backwardBtn.addEventListener('click', () => {
        this.sendMotorCommand(-30, 0);
        speedSlider.value = '-30';
        angularSlider.value = '0';
        if (speedValue) speedValue.textContent = '-30';
        if (angularValue) angularValue.textContent = '0';
      });
    }

    // Turn left button
    const leftBtn = document.getElementById('motorLeft');
    if (leftBtn) {
      leftBtn.addEventListener('click', () => {
        this.sendMotorCommand(0, -30);
        speedSlider.value = '0';
        angularSlider.value = '-30';
        if (speedValue) speedValue.textContent = '0';
        if (angularValue) angularValue.textContent = '-30';
      });
    }

    // Turn right button
    const rightBtn = document.getElementById('motorRight');
    if (rightBtn) {
      rightBtn.addEventListener('click', () => {
        this.sendMotorCommand(0, 30);
        speedSlider.value = '0';
        angularSlider.value = '30';
        if (speedValue) speedValue.textContent = '0';
        if (angularValue) angularValue.textContent = '30';
      });
    }

    // Stop button
    const stopBtn = document.getElementById('motorStop');
    if (stopBtn) {
      stopBtn.addEventListener('click', () => {
        this.sendMotorCommand(0, 0);
        speedSlider.value = '0';
        angularSlider.value = '0';
        if (speedValue) speedValue.textContent = '0';
        if (angularValue) angularValue.textContent = '0';
      });
    }
  }

  private sendMotorCommand(speed: number, angular: number): void {
    if (this.wsConnection) {
      this.wsConnection.sendCommand('motor', { speed, angular });
      console.log(`Motor command: speed=${speed}, angular=${angular}`);
    }
  }

  private playRecordedAudio(audioURL: string): void {
    // Show the audio player container
    const resultDiv = document.getElementById('micTestResult');
    const audioElement = document.getElementById('micTestAudio') as HTMLAudioElement;

    if (resultDiv && audioElement) {
      // Set audio source to the recording URL
      audioElement.src = audioURL;
      audioElement.load();

      // Show the result container
      resultDiv.style.display = 'block';

      // Auto-play the recording
      audioElement.play().catch((err) => {
        console.error('Error playing audio:', err);
      });

      console.log('Playing recorded audio from:', audioURL);
    }
  }

  private setupLightsAndAudio(): void {
    // Lights ON button
    const lightsOnBtn = document.getElementById('lightsOn');
    if (lightsOnBtn) {
      lightsOnBtn.addEventListener('click', () => {
        if (this.wsConnection) {
          this.wsConnection.sendCommand('lights', { state: 'on' });
          console.log('Lights ON command sent');
        }
      });
    }

    // Lights OFF button
    const lightsOffBtn = document.getElementById('lightsOff');
    if (lightsOffBtn) {
      lightsOffBtn.addEventListener('click', () => {
        if (this.wsConnection) {
          this.wsConnection.sendCommand('lights', { state: 'off' });
          console.log('Lights OFF command sent');
        }
      });
    }

    // Test Mic button
    const testMicBtn = document.getElementById('testMic');
    if (testMicBtn) {
      testMicBtn.addEventListener('click', () => {
        console.log('Test microphone command sent');
        if (this.wsConnection) {
          this.wsConnection.sendCommand('test_mic', {}, (response) => {
            if (response.success && response.data && response.data.audioURL) {
              this.playRecordedAudio(response.data.audioURL);
            }
          });
        }
      });
    }

    // Test Speaker button
    const testSpeakerBtn = document.getElementById('testSpeaker');
    if (testSpeakerBtn) {
      testSpeakerBtn.addEventListener('click', () => {
        if (this.wsConnection) {
          this.wsConnection.sendCommand('test_speaker', {});
          console.log('Test speaker command sent');
        }
      });
    }
  }

  private setupLoggingControls(): void {
    // Start button
    const startBtn = document.getElementById('logStart');
    if (startBtn) {
      startBtn.addEventListener('click', async () => {
        try {
          const response = await fetch(this.getApiUrl('/api/log/start'), { method: 'POST' });
          const data = await response.json();
          if (!data.success) {
            console.error('Failed to start logging:', data.error);
            alert(`Failed to start logging: ${data.error}`);
          }
          // Status will be updated automatically via WebSocket
        } catch (error) {
          console.error('Error starting logging:', error);
          alert('Error starting logging');
        }
      });
    }

    // Pause button
    const pauseBtn = document.getElementById('logPause');
    if (pauseBtn) {
      pauseBtn.addEventListener('click', async () => {
        try {
          // Use latest sensor data to check if currently paused
          const isPaused = this.latestSensorData?.log?.paused || false;

          // Toggle between pause and resume
          const endpoint = isPaused ? '/api/log/resume' : '/api/log/pause';
          const response = await fetch(this.getApiUrl(endpoint), { method: 'POST' });
          const data = await response.json();

          if (!data.success) {
            console.error('Failed to pause/resume logging:', data.error);
            alert(`Failed to pause/resume logging: ${data.error}`);
          }

          // Button text will be updated automatically via WebSocket data
        } catch (error) {
          console.error('Error pausing/resuming logging:', error);
        }
      });
    }

    // Stop button
    const stopBtn = document.getElementById('logStop');
    if (stopBtn) {
      stopBtn.addEventListener('click', async () => {
        try {
          const response = await fetch(this.getApiUrl('/api/log/stop'), { method: 'POST' });
          const data = await response.json();
          if (!data.success) {
            console.error('Failed to stop logging:', data.error);
            alert(`Failed to stop logging: ${data.error}`);
          }
          // Status will be updated automatically via WebSocket
        } catch (error) {
          console.error('Error stopping logging:', error);
          alert('Error stopping logging');
        }
      });
    }
  }

  private updateLoggingStatusDisplay(logStatus: import('./types').LogStatus): void {
    // Convert LogStatus to the format expected by UI
    const data: any = {
      active: logStatus.active,
      paused: logStatus.paused,
      record_count: logStatus.record_count,
    };

    if (logStatus.current_file) {
      data.current_file = logStatus.current_file;
    }
    if (logStatus.start_time) {
      data.start_time = logStatus.start_time;
    }
    if (logStatus.duration_seconds !== undefined) {
      data.duration_seconds = logStatus.duration_seconds;
    }

    this.ui.updateLoggingStatus(data);

    // Update pause button text based on state
    const pauseBtn = document.getElementById('logPause') as HTMLButtonElement;
    if (pauseBtn && logStatus.active) {
      pauseBtn.textContent = logStatus.paused ? 'Resume' : 'Pause';
    }
  }

  private setupCameraControls(): void {
    const restartBtn = document.getElementById('cameraRestart');
    if (restartBtn) {
      restartBtn.addEventListener('click', async () => {
        try {
          const response = await fetch(this.getApiUrl('/api/camera/control'), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ action: 'restart' }),
          });

          const data = await response.json();
          if (data.success) {
            console.log('Camera daemon restart initiated');
            alert('Camera daemon restart initiated. Streams will restart in a few seconds.');
          } else {
            console.error('Failed to restart camera daemon:', data.error);
            alert(`Failed to restart camera daemon: ${data.error || 'Unknown error'}`);
          }
        } catch (error) {
          console.error('Error restarting camera daemon:', error);
          alert('Error restarting camera daemon');
        }
      });
    }
  }

  // Connection Management Methods

  /**
   * Initialize connection on startup
   */
  private async initializeConnection(): Promise<void> {
    console.log('Initializing connection...');

    // Try auto-detection first
    const autoDetected = await autoDetectConnection();
    if (autoDetected) {
      console.log('Auto-detected connection:', autoDetected.baseUrl);

      // Check if this profile already exists
      const existing = this.connectionManager.getAllProfiles().find(
        (p) => p.baseUrl === autoDetected.baseUrl
      );

      if (existing) {
        // Use existing profile
        await this.connectToProfile(existing.id);
      } else {
        // Add auto-detected profile
        const profile = this.connectionManager.addProfile(autoDetected);
        await this.connectToProfile(profile.id);
      }
      return;
    }

    // Check for auto-connect enabled and last used profile
    if (this.connectionManager.isAutoConnectEnabled()) {
      const lastProfile = this.connectionManager.getLastUsedProfile();
      if (lastProfile) {
        console.log('Auto-connecting to last used profile:', lastProfile.name);
        await this.connectToProfile(lastProfile.id);
        return;
      }
    }

    // No auto-connect available - show connection manager
    console.log('No auto-connect available - user must select connection');
    this.connectionManagerModal.show();
  }

  /**
   * Connect to a connection profile
   */
  private async connectToProfile(profileId: string): Promise<void> {
    const profile = this.connectionManager.getProfile(profileId);
    if (!profile) {
      console.error('Profile not found:', profileId);
      return;
    }

    console.log('Connecting to profile:', profile.name, profile.baseUrl);

    // Disconnect existing connection if any
    if (this.wsConnection) {
      this.wsConnection.disconnect();
      this.wsConnection = null;
    }

    // Update connection manager state
    await this.connectionManager.connect(profileId);

    // Create new WebSocket connection
    this.wsConnection = new WebSocketConnection(
      profile.baseUrl,
      10, // Default 10Hz
      (data) => this.handleSensorData(data),
      (connected) => {
        this.ui.updateConnectionStatus(connected);
        if (connected) {
          this.connectionManager.updateConnectionState({ status: 'connected' });
        } else {
          this.connectionManager.updateConnectionState({ status: 'error', error: 'Connection lost' });
        }
      },
      (latency) => {
        this.ui.updateLatency(latency);
        this.connectionManager.updateConnectionState({ latency });
      }
    );

    // Pass WebSocket connection to CameraView for bitrate control
    this.cameraView.setWebSocketConnection(this.wsConnection);

    // Load orientation offsets from this server
    this.loadOrientationOffsets();

    // Start WebSocket connection
    this.wsConnection.connect();

    // Hide modals
    this.connectionManagerModal.hide();
    this.connectionProfileForm.hide();
  }

  /**
   * Disconnect from current rover
   */
  private disconnectFromRover(): void {
    console.log('Disconnecting from rover');

    if (this.wsConnection) {
      this.wsConnection.disconnect();
      this.wsConnection = null;
    }

    this.connectionManager.disconnect();

    // Show connection manager to select new connection
    this.connectionManagerModal.show();
  }

  /**
   * Open connection manager modal
   */
  private openConnectionManager(): void {
    this.connectionManagerModal.show();
  }

  /**
   * Add new connection profile
   */
  private addConnectionProfile(): void {
    this.connectionProfileForm.showAdd();
  }

  /**
   * Edit connection profile
   */
  private editConnectionProfile(profile: ConnectionProfile): void {
    this.connectionProfileForm.showEdit(profile);
  }

  /**
   * Handle profile saved (new or edited)
   */
  private async handleProfileSaved(profile: ConnectionProfile): Promise<void> {
    console.log('Profile saved:', profile.name);

    // If auto-connect is enabled, connect to it
    if (profile.autoConnect) {
      await this.connectToProfile(profile.id);
    } else {
      // Just show the connection manager
      this.connectionManagerModal.show();
    }
  }

  /**
   * Get base URL for API calls
   */
  private getApiUrl(path: string): string {
    const currentProfile = this.connectionManager.getCurrentProfile();
    if (currentProfile) {
      return getApiUrl(currentProfile.baseUrl, path);
    }
    // Fallback to current host (for backwards compatibility)
    return path;
  }
}

// Initialize dashboard when DOM is ready
if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => new Dashboard());
} else {
  new Dashboard();
}
