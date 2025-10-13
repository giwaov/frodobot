import { View } from '../View';
import { SensorData, NetworkInterfaceStats, APConfig, WiFiStatus, WiFiNetwork, LTEStatus, LTEConfig } from '../../types';

/**
 * CommsView - Network interface status display
 * Shows real-time status of wlan0, p2p0, and wwan0 interfaces
 */
export class CommsView implements View {
  private container: HTMLElement;
  private isActive = false;
  private previousStats: Record<string, NetworkInterfaceStats> = {};
  private apConfig: APConfig | null = null;
  private wifiStatus: WiFiStatus | null = null;
  private wifiScanInProgress = false;
  private lteStatus: LTEStatus | null = null;
  private lteConfig: LTEConfig | null = null;

  constructor(container: HTMLElement) {
    this.container = container;
    this.setupContainer();
  }

  private setupContainer(): void {
    this.container.innerHTML = `
      <div style="display: flex; flex-direction: column; height: 100%; background: #0a0e27;">
        <div style="padding: 20px 20px 0 20px;">
          <h2 style="color: #667eea; margin: 0 0 20px 0; font-size: 24px;">Network Interfaces</h2>
        </div>

        <div style="flex: 1; overflow-y: auto; padding: 0 20px 20px 20px;">
          <div id="networkInterfaces" style="display: flex; flex-direction: column; gap: 20px;">
            <!-- Network interface cards will be inserted here -->
          </div>
        </div>
      </div>
    `;
  }

  private formatBytes(bytes: number): string {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${(bytes / Math.pow(k, i)).toFixed(2)} ${sizes[i]}`;
  }

  private formatPackets(packets: number): string {
    if (packets < 1000) return packets.toString();
    if (packets < 1000000) return `${(packets / 1000).toFixed(1)}K`;
    return `${(packets / 1000000).toFixed(2)}M`;
  }

  private getStateColor(state: string): string {
    switch (state.toLowerCase()) {
      case 'up':
        return '#4ade80';
      case 'down':
        return '#ef4444';
      case 'unknown':
        return '#a0a0a0';
      default:
        return '#fbbf24';
    }
  }

  private getInterfaceTitle(name: string): string {
    switch (name) {
      case 'wlan0':
        return 'WiFi Client';
      case 'p2p0':
        return 'WiFi Access Point';
      case 'wwan0':
        return 'LTE Modem';
      default:
        return name.toUpperCase();
    }
  }

  private getInterfaceDescription(name: string): string {
    switch (name) {
      case 'wlan0':
        return 'Connects to external WiFi networks';
      case 'p2p0':
        return 'Provides direct hotspot connection';
      case 'wwan0':
        return 'Cellular data connection (Quectel EG25-G)';
      default:
        return '';
    }
  }

  private createInterfaceCard(name: string, stats: NetworkInterfaceStats): string {
    const title = this.getInterfaceTitle(name);
    const description = this.getInterfaceDescription(name);
    const stateColor = this.getStateColor(stats.state);
    const hasIP = stats.ip && stats.ip !== '';

    return `
      <div style="background: #151b35; border-radius: 8px; padding: 20px; border: 2px solid ${stateColor};">
        <!-- Header -->
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 15px;">
          <div>
            <h3 style="color: #e0e0e0; margin: 0 0 5px 0; font-size: 20px;">${title}</h3>
            <p style="color: #a0a0a0; margin: 0; font-size: 12px;">${description}</p>
          </div>
          <div style="text-align: right;">
            <div style="display: inline-block; padding: 4px 12px; background: ${stateColor}20; border: 1px solid ${stateColor}; border-radius: 4px;">
              <span style="color: ${stateColor}; font-weight: bold; font-size: 12px; text-transform: uppercase;">${stats.state}</span>
            </div>
            <div style="color: #a0a0a0; font-size: 11px; margin-top: 5px; font-family: monospace;">${name}</div>
          </div>
        </div>

        <!-- IP Address -->
        <div style="margin-bottom: 15px;">
          <span style="color: #a0a0a0; font-size: 12px;">IP Address:</span>
          <span style="color: ${hasIP ? '#4ade80' : '#ef4444'}; font-size: 14px; font-family: monospace; margin-left: 10px; font-weight: bold;">
            ${hasIP ? stats.ip : 'Not Assigned'}
          </span>
        </div>

        ${name === 'p2p0' ? this.createAPConfigSection() : ''}
        ${name === 'wlan0' ? this.createWiFiStatusSection() : ''}
        ${name === 'wwan0' ? this.createLTEStatusSection() : ''}

        <!-- Statistics Grid -->
        <div style="display: grid; grid-template-columns: repeat(2, 1fr); gap: 15px;">
          <!-- RX Stats -->
          <div style="background: #0a0e27; border-radius: 6px; padding: 12px;">
            <div style="color: #60a5fa; font-size: 11px; font-weight: bold; margin-bottom: 8px; text-transform: uppercase;">Received (RX)</div>
            <div style="display: flex; flex-direction: column; gap: 6px;">
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Packets:</span>
                <span id="${name}_rx_packets" style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px; font-weight: bold;">
                  ${this.formatPackets(stats.rx_packets)}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Bytes:</span>
                <span id="${name}_rx_bytes" style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.formatBytes(stats.rx_bytes)}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Errors:</span>
                <span id="${name}_rx_errors" style="color: ${stats.rx_errors > 0 ? '#ef4444' : '#4ade80'}; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${stats.rx_errors}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Dropped:</span>
                <span id="${name}_rx_dropped" style="color: ${stats.rx_dropped > 0 ? '#fbbf24' : '#4ade80'}; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${stats.rx_dropped}
                </span>
              </div>
            </div>
          </div>

          <!-- TX Stats -->
          <div style="background: #0a0e27; border-radius: 6px; padding: 12px;">
            <div style="color: #f87171; font-size: 11px; font-weight: bold; margin-bottom: 8px; text-transform: uppercase;">Transmitted (TX)</div>
            <div style="display: flex; flex-direction: column; gap: 6px;">
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Packets:</span>
                <span id="${name}_tx_packets" style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px; font-weight: bold;">
                  ${this.formatPackets(stats.tx_packets)}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Bytes:</span>
                <span id="${name}_tx_bytes" style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.formatBytes(stats.tx_bytes)}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Errors:</span>
                <span id="${name}_tx_errors" style="color: ${stats.tx_errors > 0 ? '#ef4444' : '#4ade80'}; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${stats.tx_errors}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Dropped:</span>
                <span id="${name}_tx_dropped" style="color: ${stats.tx_dropped > 0 ? '#fbbf24' : '#4ade80'}; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${stats.tx_dropped}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    `;
  }

  private createAPConfigSection(): string {
    if (!this.apConfig) {
      return `
        <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; margin-bottom: 8px; text-transform: uppercase;">Access Point Configuration</div>
          <div style="color: #a0a0a0; font-size: 12px;">Loading...</div>
        </div>
      `;
    }

    return `
      <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; text-transform: uppercase;">Access Point Configuration</div>
          <button id="apConfigEditBtn" style="padding: 4px 12px; background: #667eea; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 11px; font-weight: bold;">
            Edit
          </button>
        </div>
        <div style="display: flex; flex-direction: column; gap: 8px;">
          <div>
            <span style="color: #a0a0a0; font-size: 11px;">SSID:</span>
            <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px; font-weight: bold;">
              ${this.apConfig.ssid}
            </span>
          </div>
          <div>
            <span style="color: #a0a0a0; font-size: 11px;">Password:</span>
            <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
              ${this.apConfig.password}
            </span>
          </div>
        </div>
      </div>
    `;
  }

  private createWiFiStatusSection(): string {
    if (!this.wifiStatus) {
      return `
        <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; margin-bottom: 8px; text-transform: uppercase;">WiFi Client Status</div>
          <div style="color: #a0a0a0; font-size: 12px;">Loading...</div>
        </div>
      `;
    }

    const signalBars = this.getSignalBars(this.wifiStatus.quality);
    const signalColor = this.getSignalColor(this.wifiStatus.quality);

    return `
      <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; text-transform: uppercase;">WiFi Client Status</div>
          <div style="display: flex; gap: 8px;">
            <button id="wifiScanBtn" style="padding: 4px 12px; background: #667eea; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 11px; font-weight: bold;">
              Scan Networks
            </button>
          </div>
        </div>

        ${this.wifiStatus.connected ? `
          <div style="display: flex; flex-direction: column; gap: 8px;">
            <div style="display: flex; justify-content: space-between; align-items: center;">
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Connected to:</span>
                <span style="color: #4ade80; font-size: 13px; font-family: monospace; margin-left: 8px; font-weight: bold;">
                  ${this.wifiStatus.ssid}
                </span>
              </div>
              <div style="display: flex; align-items: center; gap: 4px;">
                <span style="color: ${signalColor}; font-size: 16px;">${signalBars}</span>
                <span style="color: ${signalColor}; font-size: 11px; font-weight: bold;">${this.wifiStatus.quality}%</span>
              </div>
            </div>
            <div>
              <span style="color: #a0a0a0; font-size: 11px;">Signal:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.wifiStatus.signal} dBm
              </span>
            </div>
            <div>
              <span style="color: #a0a0a0; font-size: 11px;">Link Speed:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.wifiStatus.link_speed} Mbps
              </span>
            </div>
            <div>
              <span style="color: #a0a0a0; font-size: 11px;">Frequency:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.wifiStatus.frequency} MHz
              </span>
            </div>
          </div>
        ` : `
          <div style="color: #fbbf24; font-size: 12px; margin-bottom: 12px;">
            Not connected to any network
          </div>
          <div style="color: #a0a0a0; font-size: 11px;">
            Click "Scan Networks" to view available WiFi networks and connect.
          </div>
        `}
      </div>
    `;
  }

  private createLTEStatusSection(): string {
    if (!this.lteStatus) {
      return `
        <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; margin-bottom: 8px; text-transform: uppercase;">LTE Modem Status</div>
          <div style="color: #a0a0a0; font-size: 12px;">Loading...</div>
        </div>
      `;
    }

    const signalBars = this.getSignalBars(this.lteStatus.signal_quality);
    const signalColor = this.getSignalColor(this.lteStatus.signal_quality);
    const networkTypeColor = this.lteStatus.network_type === '4G' ? '#4ade80' : this.lteStatus.network_type === '3G' ? '#60a5fa' : '#fbbf24';

    return `
      <div style="background: #0a0e27; border-radius: 6px; padding: 12px; margin-bottom: 15px;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
          <div style="color: #667eea; font-size: 11px; font-weight: bold; text-transform: uppercase;">LTE Modem Status</div>
          <button id="lteConfigBtn" style="padding: 4px 12px; background: #667eea; color: white; border: none; border-radius: 4px; cursor: pointer; font-size: 11px; font-weight: bold;">
            Configure
          </button>
        </div>

        ${this.lteStatus.connected ? `
          <div style="display: flex; flex-direction: column; gap: 8px;">
            <div style="display: flex; justify-content: space-between; align-items: center;">
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">Connected:</span>
                <span style="color: #4ade80; font-size: 13px; font-family: monospace; margin-left: 8px; font-weight: bold;">
                  ${this.lteStatus.operator}
                </span>
                ${this.lteStatus.network_type ? `
                  <span style="display: inline-block; padding: 2px 6px; background: ${networkTypeColor}20; border: 1px solid ${networkTypeColor}; border-radius: 3px; margin-left: 8px;">
                    <span style="color: ${networkTypeColor}; font-size: 10px; font-weight: bold;">${this.lteStatus.network_type}</span>
                  </span>
                ` : ''}
              </div>
              <div style="display: flex; align-items: center; gap: 4px;">
                <span style="color: ${signalColor}; font-size: 16px;">${signalBars}</span>
                <span style="color: ${signalColor}; font-size: 11px; font-weight: bold;">${this.lteStatus.signal_quality}%</span>
              </div>
            </div>
            <div>
              <span style="color: #a0a0a0; font-size: 11px;">Signal:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.lteStatus.signal_strength} dBm
              </span>
            </div>
            ${this.lteStatus.apn ? `
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">APN:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.lteStatus.apn}
                </span>
              </div>
            ` : ''}
            ${this.lteStatus.imei ? `
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">IMEI:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.lteStatus.imei}
                </span>
              </div>
            ` : ''}
            ${this.lteStatus.iccid ? `
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">ICCID:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.lteStatus.iccid}
                </span>
              </div>
            ` : ''}
            <div style="display: grid; grid-template-columns: repeat(2, 1fr); gap: 8px; margin-top: 4px;">
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">TX:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.formatBytes(this.lteStatus.data_usage_tx)}
                </span>
              </div>
              <div>
                <span style="color: #a0a0a0; font-size: 11px;">RX:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                  ${this.formatBytes(this.lteStatus.data_usage_rx)}
                </span>
              </div>
            </div>
          </div>
        ` : `
          ${!this.lteStatus.sim_present ? `
            <div style="background: #ef444420; border: 1px solid #ef4444; border-radius: 6px; padding: 12px; margin-bottom: 12px;">
              <div style="color: #ef4444; font-size: 12px; font-weight: bold; margin-bottom: 4px;">⚠️ No SIM Card Detected</div>
              <div style="color: #a0a0a0; font-size: 11px;">
                Please insert a SIM card to use cellular data. The modem is functional but cannot connect without a SIM.
              </div>
            </div>
          ` : `
            <div style="color: #fbbf24; font-size: 12px; margin-bottom: 12px;">
              ${this.lteStatus.registered ? 'Registered but not connected' : 'Not registered on cellular network'}
            </div>
            <div style="color: #a0a0a0; font-size: 11px; margin-bottom: 12px;">
              ${this.lteStatus.registered ? 'Click "Configure" to set APN and connect.' : 'Searching for network...'}
            </div>
          `}
          ${this.lteStatus.signal_strength !== 0 ? `
            <div style="margin-bottom: 8px;">
              <span style="color: #a0a0a0; font-size: 11px;">Signal:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.lteStatus.signal_strength} dBm
              </span>
              <div style="display: flex; align-items: center; gap: 4px; margin-top: 4px;">
                <span style="color: ${signalColor}; font-size: 16px;">${signalBars}</span>
                <span style="color: ${signalColor}; font-size: 11px; font-weight: bold;">${this.lteStatus.signal_quality}%</span>
              </div>
            </div>
          ` : ''}
          ${this.lteStatus.imei ? `
            <div>
              <span style="color: #a0a0a0; font-size: 11px;">IMEI:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">
                ${this.lteStatus.imei}
              </span>
            </div>
          ` : ''}
        `}
      </div>
    `;
  }

  private getSignalBars(quality: number): string {
    if (quality >= 75) return '▂▄▆█';
    if (quality >= 50) return '▂▄▆';
    if (quality >= 25) return '▂▄';
    return '▂';
  }

  private getSignalColor(quality: number): string {
    if (quality >= 75) return '#4ade80';
    if (quality >= 50) return '#60a5fa';
    if (quality >= 25) return '#fbbf24';
    return '#ef4444';
  }

  private updateInterfaceStats(name: string, stats: NetworkInterfaceStats): void {
    // Update packets
    const rxPacketsEl = document.getElementById(`${name}_rx_packets`);
    if (rxPacketsEl) {
      rxPacketsEl.textContent = this.formatPackets(stats.rx_packets);
    }

    const txPacketsEl = document.getElementById(`${name}_tx_packets`);
    if (txPacketsEl) {
      txPacketsEl.textContent = this.formatPackets(stats.tx_packets);
    }

    // Update bytes
    const rxBytesEl = document.getElementById(`${name}_rx_bytes`);
    if (rxBytesEl) {
      rxBytesEl.textContent = this.formatBytes(stats.rx_bytes);
    }

    const txBytesEl = document.getElementById(`${name}_tx_bytes`);
    if (txBytesEl) {
      txBytesEl.textContent = this.formatBytes(stats.tx_bytes);
    }

    // Update errors
    const rxErrorsEl = document.getElementById(`${name}_rx_errors`);
    if (rxErrorsEl) {
      rxErrorsEl.textContent = stats.rx_errors.toString();
      rxErrorsEl.style.color = stats.rx_errors > 0 ? '#ef4444' : '#4ade80';
    }

    const txErrorsEl = document.getElementById(`${name}_tx_errors`);
    if (txErrorsEl) {
      txErrorsEl.textContent = stats.tx_errors.toString();
      txErrorsEl.style.color = stats.tx_errors > 0 ? '#ef4444' : '#4ade80';
    }

    // Update dropped
    const rxDroppedEl = document.getElementById(`${name}_rx_dropped`);
    if (rxDroppedEl) {
      rxDroppedEl.textContent = stats.rx_dropped.toString();
      rxDroppedEl.style.color = stats.rx_dropped > 0 ? '#fbbf24' : '#4ade80';
    }

    const txDroppedEl = document.getElementById(`${name}_tx_dropped`);
    if (txDroppedEl) {
      txDroppedEl.textContent = stats.tx_dropped.toString();
      txDroppedEl.style.color = stats.tx_dropped > 0 ? '#fbbf24' : '#4ade80';
    }
  }

  private async loadAPConfig(): Promise<void> {
    try {
      const response = await fetch('/api/ap-config');
      if (!response.ok) throw new Error('Failed to load AP config');
      const config: APConfig = await response.json();
      this.apConfig = config;
    } catch (error) {
      console.error('Failed to load AP config:', error);
    }
  }

  private async loadLTEConfig(): Promise<void> {
    try {
      const response = await fetch('/api/lte/config');
      if (!response.ok) throw new Error('Failed to load LTE config');
      const result = await response.json();
      if (result.success && result.config) {
        this.lteConfig = result.config;
      }
    } catch (error) {
      console.error('Failed to load LTE config:', error);
    }
  }

  private async updateAPConfig(ssid: string, password: string): Promise<void> {
    try {
      const response = await fetch('/api/ap-config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ssid, password }),
      });

      const result = await response.json();
      if (!result.success) {
        alert(`Failed to update AP config: ${result.error || 'Unknown error'}`);
        return;
      }

      this.apConfig = result.config;
      alert('AP configuration updated successfully! Clients will need to reconnect.');

      // Reload the page after a delay to allow user to see the message
      setTimeout(() => {
        window.location.reload();
      }, 2000);
    } catch (error) {
      console.error('Failed to update AP config:', error);
      alert('Failed to update AP config. See console for details.');
    }
  }

  private async updateLTEConfig(apn: string, username: string, password: string, autoConnect: boolean): Promise<void> {
    try {
      const response = await fetch('/api/lte/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apn, username, password, auto_connect: autoConnect }),
      });

      const result = await response.json();
      if (!result.success) {
        alert(`Failed to update LTE config: ${result.error || result.message || 'Unknown error'}`);
        return;
      }

      this.lteConfig = result.config;
      alert('LTE configuration updated successfully! The modem is connecting...');

      // LTE status will be updated automatically from telemetry
    } catch (error) {
      console.error('Failed to update LTE config:', error);
      alert('Failed to update LTE config. See console for details.');
    }
  }

  private showAPConfigDialog(): void {
    if (!this.apConfig) return;

    const dialog = document.createElement('div');
    dialog.id = 'apConfigDialog';
    dialog.style.cssText = 'position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.8); display: flex; align-items: center; justify-content: center; z-index: 10000;';

    dialog.innerHTML = `
      <div style="background: #0a0e27; border: 2px solid #667eea; border-radius: 12px; padding: 24px; max-width: 500px; width: 90%;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px;">
          <h3 style="color: #667eea; margin: 0; font-size: 20px;">Configure Access Point</h3>
          <button id="closeAPConfigDialog" style="background: transparent; border: none; color: #ef4444; font-size: 24px; cursor: pointer; padding: 0; width: 32px; height: 32px;">×</button>
        </div>

        <div style="background: #151b35; padding: 16px; border-radius: 8px; margin-bottom: 20px;">
          <div style="color: #a0a0a0; font-size: 12px; margin-bottom: 8px;">Current Configuration</div>
          <div style="display: flex; flex-direction: column; gap: 6px;">
            <div>
              <span style="color: #667eea; font-size: 11px; font-weight: bold;">SSID:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">${this.apConfig.ssid}</span>
            </div>
            <div>
              <span style="color: #667eea; font-size: 11px; font-weight: bold;">Password:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">${this.apConfig.password}</span>
            </div>
          </div>
        </div>

        <div style="margin-bottom: 16px;">
          <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Network Name (SSID)</label>
          <input type="text" id="apSSID" value="${this.apConfig.ssid}" maxlength="32" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box; font-family: monospace;" placeholder="Enter SSID (max 32 characters)" />
          <div style="color: #a0a0a0; font-size: 10px; margin-top: 4px;">Maximum 32 characters</div>
        </div>

        <div style="margin-bottom: 20px;">
          <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Password</label>
          <input type="text" id="apPassword" value="${this.apConfig.password}" maxlength="63" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box; font-family: monospace;" placeholder="Enter password (8-63 characters)" />
          <div style="color: #a0a0a0; font-size: 10px; margin-top: 4px;">Minimum 8 characters, maximum 63 characters</div>
        </div>

        <div style="background: #fbbf2420; border: 1px solid #fbbf24; border-radius: 6px; padding: 12px; margin-bottom: 20px;">
          <div style="color: #fbbf24; font-size: 12px; font-weight: bold; margin-bottom: 4px;">⚠️ Warning</div>
          <div style="color: #a0a0a0; font-size: 11px;">
            Changing the Access Point configuration will disconnect all connected clients. You will need to reconnect using the new credentials.
          </div>
        </div>

        <div style="display: flex; gap: 12px; justify-content: flex-end;">
          <button id="cancelAPConfig" style="padding: 10px 20px; background: #ef4444; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Cancel
          </button>
          <button id="saveAPConfig" style="padding: 10px 20px; background: #667eea; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Save Changes
          </button>
        </div>
      </div>
    `;

    document.body.appendChild(dialog);

    const closeBtn = document.getElementById('closeAPConfigDialog');
    const cancelBtn = document.getElementById('cancelAPConfig');
    const saveBtn = document.getElementById('saveAPConfig');
    const ssidInput = document.getElementById('apSSID') as HTMLInputElement;
    const passwordInput = document.getElementById('apPassword') as HTMLInputElement;

    const closeDialog = () => {
      document.body.removeChild(dialog);
    };

    if (closeBtn) closeBtn.addEventListener('click', closeDialog);
    if (cancelBtn) cancelBtn.addEventListener('click', closeDialog);

    if (saveBtn) {
      saveBtn.addEventListener('click', () => {
        const newSSID = ssidInput.value.trim();
        const newPassword = passwordInput.value;

        // Validate SSID
        if (newSSID.length === 0 || newSSID.length > 32) {
          alert('SSID must be between 1 and 32 characters');
          ssidInput.focus();
          return;
        }

        // Validate password
        if (newPassword.length < 8 || newPassword.length > 63) {
          alert('Password must be between 8 and 63 characters');
          passwordInput.focus();
          return;
        }

        closeDialog();
        this.updateAPConfig(newSSID, newPassword);
      });
    }

    // Focus SSID input and select all
    if (ssidInput) {
      setTimeout(() => {
        ssidInput.focus();
        ssidInput.select();
      }, 100);
    }
  }

  private showLTEConfigDialog(): void {
    // Load LTE config if not already loaded
    if (!this.lteConfig) {
      this.loadLTEConfig().then(() => {
        this.showLTEConfigDialog();
      });
      return;
    }

    const dialog = document.createElement('div');
    dialog.id = 'lteConfigDialog';
    dialog.style.cssText = 'position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.8); display: flex; align-items: center; justify-content: center; z-index: 10000;';

    dialog.innerHTML = `
      <div style="background: #0a0e27; border: 2px solid #667eea; border-radius: 12px; padding: 24px; max-width: 500px; width: 90%;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px;">
          <h3 style="color: #667eea; margin: 0; font-size: 20px;">Configure LTE Modem</h3>
          <button id="closeLTEConfigDialog" style="background: transparent; border: none; color: #ef4444; font-size: 24px; cursor: pointer; padding: 0; width: 32px; height: 32px;">×</button>
        </div>

        <div style="background: #151b35; padding: 16px; border-radius: 8px; margin-bottom: 20px;">
          <div style="color: #a0a0a0; font-size: 12px; margin-bottom: 8px;">Current Configuration</div>
          <div style="display: flex; flex-direction: column; gap: 6px;">
            <div>
              <span style="color: #667eea; font-size: 11px; font-weight: bold;">APN:</span>
              <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">${this.lteConfig.apn || 'Not set'}</span>
            </div>
            ${this.lteConfig.username ? `
              <div>
                <span style="color: #667eea; font-size: 11px; font-weight: bold;">Username:</span>
                <span style="color: #e0e0e0; font-size: 13px; font-family: monospace; margin-left: 8px;">${this.lteConfig.username}</span>
              </div>
            ` : ''}
            <div>
              <span style="color: #667eea; font-size: 11px; font-weight: bold;">Auto-connect:</span>
              <span style="color: #e0e0e0; font-size: 13px; margin-left: 8px;">${this.lteConfig.auto_connect ? 'Enabled' : 'Disabled'}</span>
            </div>
          </div>
        </div>

        <div style="margin-bottom: 16px;">
          <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Access Point Name (APN) *</label>
          <input type="text" id="lteAPN" value="${this.lteConfig.apn || ''}" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box; font-family: monospace;" placeholder="e.g., broadband, internet, etc." />
          <div style="color: #a0a0a0; font-size: 10px; margin-top: 4px;">Contact your carrier for the correct APN</div>
        </div>

        <div style="margin-bottom: 16px;">
          <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Username (optional)</label>
          <input type="text" id="lteUsername" value="${this.lteConfig.username || ''}" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box; font-family: monospace;" placeholder="Leave blank if not required" />
        </div>

        <div style="margin-bottom: 20px;">
          <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Password (optional)</label>
          <input type="password" id="ltePassword" value="${this.lteConfig.password || ''}" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box; font-family: monospace;" placeholder="Leave blank if not required" />
        </div>

        <div style="margin-bottom: 20px;">
          <label style="display: flex; align-items: center; cursor: pointer;">
            <input type="checkbox" id="lteAutoConnect" ${this.lteConfig.auto_connect ? 'checked' : ''} style="margin-right: 8px; width: 18px; height: 18px; cursor: pointer;" />
            <span style="color: #e0e0e0; font-size: 13px;">Auto-connect on startup</span>
          </label>
        </div>

        <div style="background: #60a5fa20; border: 1px solid #60a5fa; border-radius: 6px; padding: 12px; margin-bottom: 20px;">
          <div style="color: #60a5fa; font-size: 12px; font-weight: bold; margin-bottom: 4px;">ℹ️ Information</div>
          <div style="color: #a0a0a0; font-size: 11px;">
            Saving will restart the LTE connection. The connection may take 10-30 seconds to establish.
          </div>
        </div>

        <div style="display: flex; gap: 12px; justify-content: flex-end;">
          <button id="cancelLTEConfig" style="padding: 10px 20px; background: #ef4444; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Cancel
          </button>
          <button id="saveLTEConfig" style="padding: 10px 20px; background: #667eea; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Save & Connect
          </button>
        </div>
      </div>
    `;

    document.body.appendChild(dialog);

    const closeBtn = document.getElementById('closeLTEConfigDialog');
    const cancelBtn = document.getElementById('cancelLTEConfig');
    const saveBtn = document.getElementById('saveLTEConfig');
    const apnInput = document.getElementById('lteAPN') as HTMLInputElement;
    const usernameInput = document.getElementById('lteUsername') as HTMLInputElement;
    const passwordInput = document.getElementById('ltePassword') as HTMLInputElement;
    const autoConnectInput = document.getElementById('lteAutoConnect') as HTMLInputElement;

    const closeDialog = () => {
      document.body.removeChild(dialog);
    };

    if (closeBtn) closeBtn.addEventListener('click', closeDialog);
    if (cancelBtn) cancelBtn.addEventListener('click', closeDialog);

    if (saveBtn) {
      saveBtn.addEventListener('click', () => {
        const newAPN = apnInput.value.trim();
        const newUsername = usernameInput.value.trim();
        const newPassword = passwordInput.value;
        const autoConnect = autoConnectInput.checked;

        // Validate APN (required)
        if (newAPN.length === 0) {
          alert('APN is required');
          apnInput.focus();
          return;
        }

        closeDialog();
        this.updateLTEConfig(newAPN, newUsername, newPassword, autoConnect);
      });
    }

    // Focus APN input and select all
    if (apnInput) {
      setTimeout(() => {
        apnInput.focus();
        apnInput.select();
      }, 100);
    }
  }

  private async scanWiFiNetworks(): Promise<WiFiNetwork[]> {
    try {
      const response = await fetch('/api/wifi/scan');
      if (!response.ok) throw new Error('Failed to scan WiFi networks');
      const result = await response.json();
      if (!result.success) {
        throw new Error(result.error || 'Failed to scan');
      }
      return result.networks || [];
    } catch (error) {
      console.error('Failed to scan WiFi networks:', error);
      throw error;
    }
  }

  private async connectToWiFi(ssid: string, password: string): Promise<void> {
    try {
      const response = await fetch('/api/wifi/connect', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ssid, password, key_mgmt: password ? 'WPA-PSK' : 'NONE' }),
      });

      const result = await response.json();
      if (!result.success) {
        throw new Error(result.error || 'Failed to connect');
      }

      alert(`Connecting to ${ssid}... WiFi status will update automatically via telemetry.`);
      // WiFi status will be updated automatically from telemetry
    } catch (error) {
      console.error('Failed to connect to WiFi:', error);
      throw error;
    }
  }

  private async showWiFiScanDialog(): Promise<void> {
    if (this.wifiScanInProgress) {
      alert('WiFi scan already in progress...');
      return;
    }

    this.wifiScanInProgress = true;

    try {
      // Show scanning message
      const scanBtn = document.getElementById('wifiScanBtn');
      if (scanBtn) {
        scanBtn.textContent = 'Scanning...';
        (scanBtn as HTMLButtonElement).disabled = true;
      }

      const networks = await this.scanWiFiNetworks();

      if (networks.length === 0) {
        alert('No WiFi networks found');
        return;
      }

      // Sort by signal quality (strongest first)
      networks.sort((a, b) => b.quality - a.quality);

      // Create network list HTML
      const networkListHtml = networks.map((network, index) => {
        const signalBars = this.getSignalBars(network.quality);
        const signalColor = this.getSignalColor(network.quality);
        const secureIcon = network.is_secure ? '🔒' : '🔓';

        return `
          <div data-network-index="${index}" style="background: #151b35; padding: 12px; margin-bottom: 8px; border-radius: 6px; cursor: pointer; border: 2px solid transparent; transition: border-color 0.2s;">
            <div style="display: flex; justify-content: space-between; align-items: center;">
              <div style="flex: 1;">
                <div style="display: flex; align-items: center; gap: 8px; margin-bottom: 4px;">
                  <span style="font-size: 14px;">${secureIcon}</span>
                  <span style="color: #e0e0e0; font-size: 14px; font-weight: bold;">${network.ssid}</span>
                </div>
                <div style="color: #a0a0a0; font-size: 11px; font-family: monospace;">
                  ${network.frequency} MHz • ${network.signal} dBm
                </div>
              </div>
              <div style="display: flex; align-items: center; gap: 6px;">
                <span style="color: ${signalColor}; font-size: 14px;">${signalBars}</span>
                <span style="color: ${signalColor}; font-size: 12px; font-weight: bold;">${network.quality}%</span>
              </div>
            </div>
          </div>
        `;
      }).join('');

      // Create dialog
      const dialog = document.createElement('div');
      dialog.id = 'wifiScanDialog';
      dialog.style.cssText = 'position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.8); display: flex; align-items: center; justify-content: center; z-index: 10000;';
      dialog.innerHTML = `
        <div style="background: #0a0e27; border: 2px solid #667eea; border-radius: 12px; padding: 24px; max-width: 600px; width: 90%; max-height: 80vh; overflow-y: auto;">
          <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px;">
            <h3 style="color: #667eea; margin: 0; font-size: 20px;">Available WiFi Networks</h3>
            <button id="closeScanDialog" style="background: transparent; border: none; color: #ef4444; font-size: 24px; cursor: pointer; padding: 0; width: 32px; height: 32px;">×</button>
          </div>
          <div style="color: #a0a0a0; font-size: 12px; margin-bottom: 16px;">
            Click on a network to connect
          </div>
          <div id="networkList">
            ${networkListHtml}
          </div>
        </div>
      `;

      document.body.appendChild(dialog);

      // Add event listeners
      const closeBtn = document.getElementById('closeScanDialog');
      if (closeBtn) {
        closeBtn.addEventListener('click', () => {
          document.body.removeChild(dialog);
        });
      }

      // Add click handlers for each network
      networks.forEach((network, index) => {
        const networkEl = dialog.querySelector(`[data-network-index="${index}"]`);
        if (networkEl) {
          networkEl.addEventListener('mouseenter', () => {
            (networkEl as HTMLElement).style.borderColor = '#667eea';
          });
          networkEl.addEventListener('mouseleave', () => {
            (networkEl as HTMLElement).style.borderColor = 'transparent';
          });
          networkEl.addEventListener('click', () => {
            document.body.removeChild(dialog);
            this.showConnectDialog(network);
          });
        }
      });

    } catch (error) {
      alert(`Failed to scan WiFi networks: ${error}`);
    } finally {
      this.wifiScanInProgress = false;
      const scanBtn = document.getElementById('wifiScanBtn');
      if (scanBtn) {
        scanBtn.textContent = 'Scan Networks';
        (scanBtn as HTMLButtonElement).disabled = false;
      }
    }
  }

  private showConnectDialog(network: WiFiNetwork): void {
    const dialog = document.createElement('div');
    dialog.id = 'wifiConnectDialog';
    dialog.style.cssText = 'position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.8); display: flex; align-items: center; justify-content: center; z-index: 10000;';

    const signalBars = this.getSignalBars(network.quality);
    const signalColor = this.getSignalColor(network.quality);

    dialog.innerHTML = `
      <div style="background: #0a0e27; border: 2px solid #667eea; border-radius: 12px; padding: 24px; max-width: 500px; width: 90%;">
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px;">
          <h3 style="color: #667eea; margin: 0; font-size: 20px;">Connect to WiFi</h3>
          <button id="closeConnectDialog" style="background: transparent; border: none; color: #ef4444; font-size: 24px; cursor: pointer; padding: 0; width: 32px; height: 32px;">×</button>
        </div>

        <div style="background: #151b35; padding: 16px; border-radius: 8px; margin-bottom: 20px;">
          <div style="display: flex; justify-content: space-between; align-items: center;">
            <div>
              <div style="color: #e0e0e0; font-size: 16px; font-weight: bold; margin-bottom: 8px;">${network.ssid}</div>
              <div style="color: #a0a0a0; font-size: 12px;">${network.frequency} MHz • ${network.is_secure ? 'Secured' : 'Open'}</div>
            </div>
            <div style="display: flex; align-items: center; gap: 6px;">
              <span style="color: ${signalColor}; font-size: 16px;">${signalBars}</span>
              <span style="color: ${signalColor}; font-size: 12px; font-weight: bold;">${network.quality}%</span>
            </div>
          </div>
        </div>

        ${network.is_secure ? `
          <div style="margin-bottom: 20px;">
            <label style="color: #a0a0a0; font-size: 12px; display: block; margin-bottom: 8px;">Password</label>
            <input type="password" id="wifiPassword" style="width: 100%; padding: 10px; background: #151b35; border: 2px solid #667eea; border-radius: 6px; color: #e0e0e0; font-size: 14px; box-sizing: border-box;" placeholder="Enter WiFi password" />
          </div>
        ` : `
          <div style="color: #4ade80; font-size: 12px; margin-bottom: 20px; padding: 10px; background: #4ade8020; border-radius: 6px;">
            This is an open network and does not require a password.
          </div>
        `}

        <div style="display: flex; gap: 12px; justify-content: flex-end;">
          <button id="cancelConnect" style="padding: 10px 20px; background: #ef4444; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Cancel
          </button>
          <button id="confirmConnect" style="padding: 10px 20px; background: #667eea; color: white; border: none; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: bold;">
            Connect
          </button>
        </div>
      </div>
    `;

    document.body.appendChild(dialog);

    const closeBtn = document.getElementById('closeConnectDialog');
    const cancelBtn = document.getElementById('cancelConnect');
    const connectBtn = document.getElementById('confirmConnect');

    const closeDialog = () => {
      document.body.removeChild(dialog);
    };

    if (closeBtn) closeBtn.addEventListener('click', closeDialog);
    if (cancelBtn) cancelBtn.addEventListener('click', closeDialog);

    if (connectBtn) {
      connectBtn.addEventListener('click', async () => {
        const passwordInput = document.getElementById('wifiPassword') as HTMLInputElement;
        const password = network.is_secure ? (passwordInput?.value || '') : '';

        if (network.is_secure && password.length < 8) {
          alert('Password must be at least 8 characters');
          return;
        }

        try {
          closeDialog();
          await this.connectToWiFi(network.ssid, password);
        } catch (error) {
          alert(`Failed to connect: ${error}`);
        }
      });
    }

    // Focus password input if present
    if (network.is_secure) {
      const passwordInput = document.getElementById('wifiPassword') as HTMLInputElement;
      if (passwordInput) {
        setTimeout(() => passwordInput.focus(), 100);
      }
    }
  }

  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';
    console.log('CommsView activated');

    // Load AP config and LTE config when view is activated (WiFi and LTE status come from telemetry)
    this.loadAPConfig();
    this.loadLTEConfig();
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  public onDataUpdate(data: SensorData): void {
    if (!this.isActive) return;

    const networkData = data.network;
    if (!networkData) return;

    // Update WiFi status from telemetry
    const wifiChanged = !this.wifiStatus ||
                        this.wifiStatus.connected !== data.wifi.connected ||
                        this.wifiStatus.ssid !== data.wifi.ssid ||
                        this.wifiStatus.quality !== data.wifi.quality;
    this.wifiStatus = data.wifi;

    // Update LTE status from telemetry
    const lteChanged = !this.lteStatus ||
                       this.lteStatus.connected !== data.lte.connected ||
                       this.lteStatus.registered !== data.lte.registered ||
                       this.lteStatus.signal_quality !== data.lte.signal_quality;
    this.lteStatus = data.lte;

    const container = document.getElementById('networkInterfaces');
    if (!container) return;

    // Define the order of interfaces
    const interfaceOrder = ['wlan0', 'p2p0', 'wwan0'];

    // Check if we need to recreate the interface cards (first render or structure changed or WiFi/LTE changed)
    const existingInterfaces = Object.keys(this.previousStats);
    const currentInterfaces = Object.keys(networkData);
    const needsRecreate = existingInterfaces.length === 0 ||
                          !interfaceOrder.every(name => currentInterfaces.includes(name)) ||
                          wifiChanged ||
                          lteChanged;

    if (needsRecreate) {
      // Recreate all interface cards in the specified order
      const cards = interfaceOrder
        .filter(name => networkData[name])
        .map(name => this.createInterfaceCard(name, networkData[name]))
        .join('');
      container.innerHTML = cards;
      this.previousStats = { ...networkData };

      // Attach event listeners for buttons
      const apEditBtn = document.getElementById('apConfigEditBtn');
      if (apEditBtn) {
        apEditBtn.addEventListener('click', () => this.showAPConfigDialog());
      }

      const wifiScanBtn = document.getElementById('wifiScanBtn');
      if (wifiScanBtn) {
        wifiScanBtn.addEventListener('click', () => this.showWiFiScanDialog());
      }

      const lteConfigBtn = document.getElementById('lteConfigBtn');
      if (lteConfigBtn) {
        lteConfigBtn.addEventListener('click', () => this.showLTEConfigDialog());
      }
    } else {
      // Update existing cards
      for (const [name, stats] of Object.entries(networkData)) {
        this.updateInterfaceStats(name, stats);
      }
      this.previousStats = { ...networkData };
    }
  }

  public dispose(): void {
    this.onDeactivate();
  }
}
