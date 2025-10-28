import type { ConnectionProfile, ConnectionState } from '../types';
import { ConnectionManager } from '../services/ConnectionManager';

export class ConnectionManagerModal {
  private container: HTMLElement;
  private modal: HTMLElement | null = null;
  private connectionManager: ConnectionManager;
  private connectionState: ConnectionState;
  private onConnect: (profileId: string) => void;
  private onDisconnect: () => void;
  private onEdit: (profile: ConnectionProfile) => void;
  private onAdd: () => void;

  constructor(
    container: HTMLElement,
    connectionManager: ConnectionManager,
    connectionState: ConnectionState,
    callbacks: {
      onConnect: (profileId: string) => void;
      onDisconnect: () => void;
      onEdit: (profile: ConnectionProfile) => void;
      onAdd: () => void;
    }
  ) {
    this.container = container;
    this.connectionManager = connectionManager;
    this.connectionState = connectionState;
    this.onConnect = callbacks.onConnect;
    this.onDisconnect = callbacks.onDisconnect;
    this.onEdit = callbacks.onEdit;
    this.onAdd = callbacks.onAdd;
  }

  /**
   * Show the modal
   */
  show(): void {
    if (this.modal) {
      this.modal.style.display = 'flex';
      return;
    }

    this.modal = document.createElement('div');
    this.modal.className = 'connection-manager-modal';
    this.render();
    this.container.appendChild(this.modal);

    // Close on background click
    this.modal.addEventListener('click', (e) => {
      if (e.target === this.modal) {
        this.hide();
      }
    });

    // Close on Escape key
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        this.hide();
        document.removeEventListener('keydown', handleEscape);
      }
    };
    document.addEventListener('keydown', handleEscape);
  }

  /**
   * Hide the modal
   */
  hide(): void {
    if (this.modal) {
      this.modal.style.display = 'none';
    }
  }

  /**
   * Update connection state and re-render
   */
  updateState(state: ConnectionState): void {
    this.connectionState = state;
    if (this.modal && this.modal.style.display === 'flex') {
      this.render();
    }
  }

  /**
   * Render the modal
   */
  private render(): void {
    if (!this.modal) return;

    const profiles = this.connectionManager.getAllProfiles();
    const currentProfileId = this.connectionState.currentProfile?.id;

    this.modal.innerHTML = `
      <div class="connection-manager-content">
        <div class="connection-manager-header">
          <h2>🔌 Connection Manager</h2>
          <button class="btn-close" title="Close">✕</button>
        </div>

        <div class="connection-manager-body">
          ${profiles.length > 0 ? this.renderProfiles(profiles, currentProfileId) : this.renderEmpty()}
        </div>

        <div class="connection-manager-footer">
          <button class="btn-add-connection">➕ Add New Connection</button>
        </div>
      </div>
    `;

    this.attachEventListeners();
  }

  /**
   * Render profile list
   */
  private renderProfiles(profiles: ConnectionProfile[], currentProfileId?: string): string {
    return `
      <div class="connection-profiles-list">
        ${profiles.map((profile) => this.renderProfile(profile, currentProfileId === profile.id)).join('')}
      </div>
    `;
  }

  /**
   * Render a single profile
   */
  private renderProfile(profile: ConnectionProfile, isConnected: boolean): string {
    const indicator = isConnected ? '●' : '○';
    const statusClass = isConnected ? 'connected' : 'disconnected';
    const lastUsedText = profile.lastUsed
      ? `Last used: ${this.formatRelativeTime(profile.lastUsed)}`
      : 'Never used';

    const actionButtons = isConnected
      ? `<button class="btn-disconnect" data-id="${profile.id}">🔌 Disconnect</button>`
      : `
          <button class="btn-connect" data-id="${profile.id}">🔌 Connect</button>
          <button class="btn-edit" data-id="${profile.id}">✏️ Edit</button>
          <button class="btn-delete" data-id="${profile.id}">🗑️ Delete</button>
        `;

    const statusBadge = isConnected
      ? `<span class="status-badge connected">✅ Connected</span>`
      : '';

    return `
      <div class="connection-profile ${statusClass}" data-id="${profile.id}">
        <div class="profile-header">
          <span class="profile-indicator ${statusClass}">${indicator}</span>
          <div class="profile-info">
            <div class="profile-name">${this.escapeHtml(profile.name)} ${statusBadge}</div>
            <div class="profile-url">${this.escapeHtml(profile.baseUrl)}</div>
            ${profile.description ? `<div class="profile-description">${this.escapeHtml(profile.description)}</div>` : ''}
            <div class="profile-meta">${lastUsedText}</div>
          </div>
        </div>
        <div class="profile-actions">
          ${actionButtons}
        </div>
      </div>
    `;
  }

  /**
   * Render empty state
   */
  private renderEmpty(): string {
    return `
      <div class="connection-profiles-empty">
        <div class="empty-icon">🔌</div>
        <div class="empty-title">No Connections Saved</div>
        <div class="empty-description">Add your first connection to get started</div>
      </div>
    `;
  }

  /**
   * Attach event listeners
   */
  private attachEventListeners(): void {
    if (!this.modal) return;

    // Close button
    const closeBtn = this.modal.querySelector('.btn-close');
    if (closeBtn) {
      closeBtn.addEventListener('click', () => this.hide());
    }

    // Add connection button
    const addBtn = this.modal.querySelector('.btn-add-connection');
    if (addBtn) {
      addBtn.addEventListener('click', () => {
        this.hide();
        this.onAdd();
      });
    }

    // Connect buttons
    this.modal.querySelectorAll('.btn-connect').forEach((btn) => {
      btn.addEventListener('click', () => {
        const profileId = (btn as HTMLElement).dataset.id;
        if (profileId) {
          this.onConnect(profileId);
        }
      });
    });

    // Disconnect buttons
    this.modal.querySelectorAll('.btn-disconnect').forEach((btn) => {
      btn.addEventListener('click', () => {
        this.onDisconnect();
      });
    });

    // Edit buttons
    this.modal.querySelectorAll('.btn-edit').forEach((btn) => {
      btn.addEventListener('click', () => {
        const profileId = (btn as HTMLElement).dataset.id;
        if (profileId) {
          const profile = this.connectionManager.getProfile(profileId);
          if (profile) {
            this.hide();
            this.onEdit(profile);
          }
        }
      });
    });

    // Delete buttons
    this.modal.querySelectorAll('.btn-delete').forEach((btn) => {
      btn.addEventListener('click', () => {
        const profileId = (btn as HTMLElement).dataset.id;
        if (profileId) {
          const profile = this.connectionManager.getProfile(profileId);
          if (profile && confirm(`Delete connection "${profile.name}"?`)) {
            this.connectionManager.deleteProfile(profileId);
            this.render(); // Re-render after delete
          }
        }
      });
    });
  }

  /**
   * Format relative time
   */
  private formatRelativeTime(timestamp: number): string {
    const now = Date.now();
    const diff = now - timestamp;

    const seconds = Math.floor(diff / 1000);
    const minutes = Math.floor(seconds / 60);
    const hours = Math.floor(minutes / 60);
    const days = Math.floor(hours / 24);

    if (seconds < 60) return 'just now';
    if (minutes < 60) return `${minutes} minute${minutes > 1 ? 's' : ''} ago`;
    if (hours < 24) return `${hours} hour${hours > 1 ? 's' : ''} ago`;
    if (days < 30) return `${days} day${days > 1 ? 's' : ''} ago`;

    const date = new Date(timestamp);
    return date.toLocaleDateString();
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
   * Destroy the modal
   */
  destroy(): void {
    if (this.modal) {
      this.modal.remove();
      this.modal = null;
    }
  }
}
