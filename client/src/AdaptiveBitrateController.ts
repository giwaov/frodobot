/**
 * Adaptive Bitrate Controller for WebRTC Streams
 *
 * Monitors WebRTC connection quality and automatically adjusts
 * camera encoder bitrate based on network conditions.
 */

import { WebSocketConnection } from './websocket';

interface BitrateStats {
  packetsLost: number;
  packetsReceived: number;
  bytesReceived: number;
  jitter: number;
  timestamp: number;
}

interface BitrateConfig {
  // Thresholds for downgrade
  packetLossThreshold: number;      // % packet loss to trigger downgrade
  highJitterThreshold: number;      // jitter (ms) to trigger downgrade

  // Thresholds for upgrade
  lowPacketLossThreshold: number;   // % packet loss needed for upgrade
  lowJitterThreshold: number;       // jitter (ms) needed for upgrade

  // Hysteresis settings
  minTimeBetweenChanges: number;    // ms between bitrate changes
  consecutiveSamplesNeeded: number; // samples before change

  // Monitoring interval
  statsCheckInterval: number;       // ms between stats checks
}

const DEFAULT_CONFIG: BitrateConfig = {
  packetLossThreshold: 2.0,         // 2% packet loss = downgrade
  highJitterThreshold: 50,          // 50ms jitter = downgrade
  lowPacketLossThreshold: 0.5,      // <0.5% packet loss = can upgrade
  lowJitterThreshold: 20,           // <20ms jitter = can upgrade
  minTimeBetweenChanges: 10000,     // 10s between changes
  consecutiveSamplesNeeded: 3,      // 3 consecutive samples
  statsCheckInterval: 2000,         // Check every 2s
};

// Available bitrate steps (kbps)
const BITRATE_STEPS = [256, 512, 1024, 2048, 4096];

export class AdaptiveBitrateController {
  private wsConnection: WebSocketConnection;
  private cameraId: number;
  private peerConnection: RTCPeerConnection | null = null;
  private config: BitrateConfig;

  private enabled = false;
  private intervalId: number | null = null;

  private currentBitrate = 1024; // Start at medium
  private lastChangeTime = 0;
  private lastStats: BitrateStats | null = null;

  private consecutiveGoodSamples = 0;
  private consecutiveBadSamples = 0;

  // Callbacks
  private onBitrateChange?: (bitrate: number) => void;
  private onStatusChange?: (status: string) => void;

  constructor(
    wsConnection: WebSocketConnection,
    cameraId: number,
    config: Partial<BitrateConfig> = {}
  ) {
    this.wsConnection = wsConnection;
    this.cameraId = cameraId;
    this.config = { ...DEFAULT_CONFIG, ...config };
  }

  /**
   * Attach to a WebRTC peer connection and start monitoring
   */
  public attach(peerConnection: RTCPeerConnection): void {
    this.peerConnection = peerConnection;

    if (this.enabled && !this.intervalId) {
      this.startMonitoring();
    }
  }

  /**
   * Detach from current peer connection
   */
  public detach(): void {
    this.stopMonitoring();
    this.peerConnection = null;
  }

  /**
   * Enable adaptive bitrate control
   */
  public enable(): void {
    this.enabled = true;

    if (this.peerConnection && !this.intervalId) {
      this.startMonitoring();
    }

    this.updateStatus('Adaptive bitrate enabled');
  }

  /**
   * Disable adaptive bitrate control
   */
  public disable(): void {
    this.enabled = false;
    this.stopMonitoring();
    this.updateStatus('Adaptive bitrate disabled');
  }

  /**
   * Check if adaptive bitrate is enabled
   */
  public isEnabled(): boolean {
    return this.enabled;
  }

  /**
   * Set callback for bitrate changes
   */
  public onBitrateChanged(callback: (bitrate: number) => void): void {
    this.onBitrateChange = callback;
  }

  /**
   * Set callback for status updates
   */
  public onStatusUpdated(callback: (status: string) => void): void {
    this.onStatusChange = callback;
  }

  /**
   * Get current bitrate
   */
  public getCurrentBitrate(): number {
    return this.currentBitrate;
  }

  private startMonitoring(): void {
    this.stopMonitoring();

    this.intervalId = window.setInterval(() => {
      this.checkStats();
    }, this.config.statsCheckInterval);

    console.log('Adaptive bitrate monitoring started');
  }

  private stopMonitoring(): void {
    if (this.intervalId) {
      clearInterval(this.intervalId);
      this.intervalId = null;
    }
  }

  private async checkStats(): Promise<void> {
    if (!this.peerConnection) {
      return;
    }

    try {
      const stats = await this.peerConnection.getStats();
      let videoStats: BitrateStats | null = null;

      stats.forEach((report) => {
        // Look for inbound video RTP stream
        if (report.type === 'inbound-rtp' && report.kind === 'video') {
          videoStats = {
            packetsLost: report.packetsLost || 0,
            packetsReceived: report.packetsReceived || 0,
            bytesReceived: report.bytesReceived || 0,
            jitter: report.jitter || 0,
            timestamp: report.timestamp || Date.now(),
          };
        }
      });

      if (videoStats) {
        this.analyzeStats(videoStats);
        this.lastStats = videoStats;
      }
    } catch (error) {
      console.error('Error getting WebRTC stats:', error);
    }
  }

  private analyzeStats(currentStats: BitrateStats): void {
    if (!this.lastStats) {
      // First sample, nothing to compare
      return;
    }

    // Calculate metrics since last check
    const packetsDelta = currentStats.packetsReceived - this.lastStats.packetsReceived;
    const lostDelta = currentStats.packetsLost - this.lastStats.packetsLost;

    if (packetsDelta <= 0) {
      // No packets received, skip this sample
      return;
    }

    const packetLossPercent = (lostDelta / packetsDelta) * 100;
    const jitterMs = currentStats.jitter * 1000; // Convert to ms

    // Determine if conditions are good or bad
    const isGood =
      packetLossPercent < this.config.lowPacketLossThreshold &&
      jitterMs < this.config.lowJitterThreshold;

    const isBad =
      packetLossPercent > this.config.packetLossThreshold ||
      jitterMs > this.config.highJitterThreshold;

    // Track consecutive samples
    if (isGood) {
      this.consecutiveGoodSamples++;
      this.consecutiveBadSamples = 0;
    } else if (isBad) {
      this.consecutiveBadSamples++;
      this.consecutiveGoodSamples = 0;
    } else {
      // Neutral - reset counters
      this.consecutiveGoodSamples = 0;
      this.consecutiveBadSamples = 0;
    }

    // Log current conditions
    console.log(
      `WebRTC Stats - Loss: ${packetLossPercent.toFixed(2)}%, ` +
      `Jitter: ${jitterMs.toFixed(1)}ms, ` +
      `Good: ${this.consecutiveGoodSamples}, Bad: ${this.consecutiveBadSamples}`
    );

    // Check if enough time has passed since last change
    const timeSinceLastChange = Date.now() - this.lastChangeTime;
    if (timeSinceLastChange < this.config.minTimeBetweenChanges) {
      return;
    }

    // Decide if we should change bitrate
    if (
      this.consecutiveBadSamples >= this.config.consecutiveSamplesNeeded &&
      this.canDowngrade()
    ) {
      this.downgradeBitrate(packetLossPercent, jitterMs);
    } else if (
      this.consecutiveGoodSamples >= this.config.consecutiveSamplesNeeded * 2 && // More cautious upgrading
      this.canUpgrade()
    ) {
      this.upgradeBitrate();
    }
  }

  private canUpgrade(): boolean {
    const currentIndex = BITRATE_STEPS.indexOf(this.currentBitrate);
    return currentIndex >= 0 && currentIndex < BITRATE_STEPS.length - 1;
  }

  private canDowngrade(): boolean {
    const currentIndex = BITRATE_STEPS.indexOf(this.currentBitrate);
    return currentIndex > 0;
  }

  private upgradeBitrate(): void {
    const currentIndex = BITRATE_STEPS.indexOf(this.currentBitrate);
    const newBitrate = BITRATE_STEPS[currentIndex + 1];

    this.changeBitrate(newBitrate, 'upgrade');
  }

  private downgradeBitrate(packetLoss: number, jitter: number): void {
    const currentIndex = BITRATE_STEPS.indexOf(this.currentBitrate);
    const newBitrate = BITRATE_STEPS[currentIndex - 1];

    this.changeBitrate(
      newBitrate,
      'downgrade',
      `Loss: ${packetLoss.toFixed(1)}%, Jitter: ${jitter.toFixed(1)}ms`
    );
  }

  private changeBitrate(newBitrate: number, direction: string, reason?: string): void {
    console.log(`Adaptive bitrate ${direction}: ${this.currentBitrate} → ${newBitrate} kbps` +
                (reason ? ` (${reason})` : ''));

    // Send command to server
    this.wsConnection.sendCommand('set_bitrate', {
      camera_id: this.cameraId,
      bitrate_kbps: newBitrate,
    }, (response: any) => {
      if (response.success) {
        this.currentBitrate = newBitrate;
        this.lastChangeTime = Date.now();
        this.consecutiveGoodSamples = 0;
        this.consecutiveBadSamples = 0;

        // Notify callback
        if (this.onBitrateChange) {
          this.onBitrateChange(newBitrate);
        }

        this.updateStatus(
          `Auto-adjusted to ${newBitrate} kbps (${direction})` +
          (reason ? `: ${reason}` : '')
        );
      } else {
        console.error('Failed to change bitrate:', response.error);
      }
    });
  }

  private updateStatus(status: string): void {
    if (this.onStatusChange) {
      this.onStatusChange(status);
    }
  }
}
