import { View } from '../View';
import { SensorData, NetworkInterfaceStats } from '../../types';

/**
 * CommsView - Network interface status display
 * Shows real-time status of wlan0, p2p0, and wwan0 interfaces
 */
export class CommsView implements View {
  private container: HTMLElement;
  private isActive = false;
  private previousStats: Record<string, NetworkInterfaceStats> = {};

  constructor(container: HTMLElement) {
    this.container = container;
    this.setupContainer();
  }

  private setupContainer(): void {
    this.container.innerHTML = `
      <div style="padding: 20px; background: #0a0e27; height: 100%; overflow-y: auto;">
        <h2 style="color: #667eea; margin-bottom: 20px; font-size: 24px;">Network Interfaces</h2>

        <div id="networkInterfaces" style="display: flex; flex-direction: column; gap: 20px;">
          <!-- Network interface cards will be inserted here -->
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

  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';
    console.log('CommsView activated');
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  public onDataUpdate(data: SensorData): void {
    if (!this.isActive) return;

    const networkData = data.network;
    if (!networkData) return;

    const container = document.getElementById('networkInterfaces');
    if (!container) return;

    // Define the order of interfaces
    const interfaceOrder = ['wlan0', 'p2p0', 'wwan0'];

    // Check if we need to recreate the interface cards (first render or structure changed)
    const existingInterfaces = Object.keys(this.previousStats);
    const currentInterfaces = Object.keys(networkData);
    const needsRecreate = existingInterfaces.length === 0 ||
                          !interfaceOrder.every(name => currentInterfaces.includes(name));

    if (needsRecreate) {
      // Recreate all interface cards in the specified order
      const cards = interfaceOrder
        .filter(name => networkData[name])
        .map(name => this.createInterfaceCard(name, networkData[name]))
        .join('');
      container.innerHTML = cards;
      this.previousStats = { ...networkData };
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
