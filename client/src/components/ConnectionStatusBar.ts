import type { ConnectionState, ConnectionProfile } from '../types';

export class ConnectionStatusBar {
  private container: HTMLElement;
  private statusElement: HTMLElement;
  private connectionState: ConnectionState = { status: 'disconnected' };
  private onManageClick: () => void;
  private onConnectClick: () => void;
  private onDisconnectClick: () => void;

  constructor(
    container: HTMLElement,
    onManageClick: () => void,
    onConnectClick: () => void,
    onDisconnectClick: () => void
  ) {
    this.container = container;
    this.onManageClick = onManageClick;
    this.onConnectClick = onConnectClick;
    this.onDisconnectClick = onDisconnectClick;

    this.statusElement = document.createElement('div');
    this.statusElement.className = 'connection-status-bar';

    this.container.appendChild(this.statusElement);
    this.render();
  }

  /**
   * Update connection state and re-render
   */
  updateState(state: ConnectionState): void {
    this.connectionState = state;
    this.render();
  }

  /**
   * Render the connection status bar
   */
  private render(): void {
    const { status, currentProfile, latency } = this.connectionState;

    if (status === 'connected' && currentProfile) {
      this.renderConnected(currentProfile, latency);
    } else if (status === 'connecting' && currentProfile) {
      this.renderConnecting(currentProfile);
    } else if (status === 'error') {
      this.renderError();
    } else {
      this.renderDisconnected();
    }
  }

  /**
   * Render connected state
   */
  private renderConnected(profile: ConnectionProfile, latency?: number): void {
    const latencyText = latency !== undefined ? ` | ${latency}ms` : '';

    this.statusElement.innerHTML = `
      <div class="connection-status-content connected">
        <span class="connection-indicator connected"></span>
        <div class="connection-info">
          <div class="connection-name">Connected: ${this.escapeHtml(profile.name)}</div>
          <div class="connection-url">${this.escapeHtml(profile.baseUrl)}${latencyText}</div>
        </div>
        <div class="connection-actions">
          <button class="btn-manage" title="Manage Connections">⚙️ Manage</button>
          <button class="btn-disconnect" title="Disconnect">🔌 Disconnect</button>
        </div>
      </div>
    `;

    this.attachEventListeners();
  }

  /**
   * Render connecting state
   */
  private renderConnecting(profile: ConnectionProfile): void {
    this.statusElement.innerHTML = `
      <div class="connection-status-content connecting">
        <span class="connection-indicator connecting"></span>
        <div class="connection-info">
          <div class="connection-name">Connecting to ${this.escapeHtml(profile.name)}...</div>
          <div class="connection-url">${this.escapeHtml(profile.baseUrl)}</div>
        </div>
        <div class="connection-actions">
          <button class="btn-manage" title="Manage Connections">⚙️ Manage</button>
        </div>
      </div>
    `;

    this.attachEventListeners();
  }

  /**
   * Render error state
   */
  private renderError(): void {
    this.statusElement.innerHTML = `
      <div class="connection-status-content error">
        <span class="connection-indicator error"></span>
        <div class="connection-info">
          <div class="connection-name">Connection Error</div>
          <div class="connection-url">Failed to connect</div>
        </div>
        <div class="connection-actions">
          <button class="btn-manage" title="Manage Connections">⚙️ Manage</button>
        </div>
      </div>
    `;

    this.attachEventListeners();
  }

  /**
   * Render disconnected state
   */
  private renderDisconnected(): void {
    this.statusElement.innerHTML = `
      <div class="connection-status-content disconnected">
        <span class="connection-indicator disconnected"></span>
        <div class="connection-info">
          <div class="connection-name">Disconnected</div>
        </div>
        <div class="connection-actions">
          <button class="btn-connect" title="Connect to Rover">🔌 Connect to Rover...</button>
        </div>
      </div>
    `;

    this.attachEventListeners();
  }

  /**
   * Attach event listeners to buttons
   */
  private attachEventListeners(): void {
    const manageBtn = this.statusElement.querySelector('.btn-manage');
    if (manageBtn) {
      manageBtn.addEventListener('click', () => this.onManageClick());
    }

    const connectBtn = this.statusElement.querySelector('.btn-connect');
    if (connectBtn) {
      connectBtn.addEventListener('click', () => this.onConnectClick());
    }

    const disconnectBtn = this.statusElement.querySelector('.btn-disconnect');
    if (disconnectBtn) {
      disconnectBtn.addEventListener('click', () => this.onDisconnectClick());
    }
  }

  /**
   * Escape HTML to prevent XSS
   */
  private escapeHtml(text: string): string {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
  }

  /**
   * Destroy the component
   */
  destroy(): void {
    this.statusElement.remove();
  }
}
