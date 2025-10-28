import type { ConnectionProfile } from '../types';
import { ConnectionManager, validateBaseUrl, testConnection } from '../services/ConnectionManager';

export class ConnectionProfileForm {
  private container: HTMLElement;
  private modal: HTMLElement | null = null;
  private connectionManager: ConnectionManager;
  private editingProfile: ConnectionProfile | null = null;
  private onSave: (profile: ConnectionProfile) => void;
  private onCancel: () => void;

  constructor(
    container: HTMLElement,
    connectionManager: ConnectionManager,
    callbacks: {
      onSave: (profile: ConnectionProfile) => void;
      onCancel: () => void;
    }
  ) {
    this.container = container;
    this.connectionManager = connectionManager;
    this.onSave = callbacks.onSave;
    this.onCancel = callbacks.onCancel;
  }

  /**
   * Show the form for adding a new profile
   */
  showAdd(): void {
    this.editingProfile = null;
    this.show();
  }

  /**
   * Show the form for editing an existing profile
   */
  showEdit(profile: ConnectionProfile): void {
    this.editingProfile = profile;
    this.show();
  }

  /**
   * Show the modal
   */
  private show(): void {
    if (this.modal) {
      this.modal.style.display = 'flex';
      this.render();
      return;
    }

    this.modal = document.createElement('div');
    this.modal.className = 'connection-profile-form-modal';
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
      this.onCancel();
    }
  }

  /**
   * Render the form
   */
  private render(): void {
    if (!this.modal) return;

    const isEditing = this.editingProfile !== null;
    const title = isEditing ? '✏️ Edit Connection' : '➕ Add New Connection';

    const name = this.editingProfile?.name || '';
    const baseUrl = this.editingProfile?.baseUrl || '';
    const description = this.editingProfile?.description || '';
    const autoConnect = this.editingProfile?.autoConnect || false;

    this.modal.innerHTML = `
      <div class="connection-profile-form-content">
        <div class="connection-profile-form-header">
          <h2>${title}</h2>
          <button class="btn-close" title="Close">✕</button>
        </div>

        <form class="connection-profile-form" id="connectionProfileForm">
          <div class="form-group">
            <label for="profileName">Connection Name:</label>
            <input
              type="text"
              id="profileName"
              name="name"
              value="${this.escapeHtml(name)}"
              placeholder="e.g., Rover #1, Test Rover"
              required
              autocomplete="off"
            />
          </div>

          <div class="form-group">
            <label for="profileBaseUrl">Base URL:</label>
            <input
              type="url"
              id="profileBaseUrl"
              name="baseUrl"
              value="${this.escapeHtml(baseUrl)}"
              placeholder="http://192.168.4.1:3000"
              required
              autocomplete="off"
            />
            <div class="form-hint">Enter the base URL (e.g., http://192.168.4.1:3000)</div>
            <div class="form-error" id="urlError"></div>
          </div>

          <div class="form-group">
            <label for="profileDescription">Description (optional):</label>
            <textarea
              id="profileDescription"
              name="description"
              placeholder="e.g., Home WiFi connection"
              rows="2"
            >${this.escapeHtml(description)}</textarea>
          </div>

          <div class="form-group-checkbox">
            <label>
              <input
                type="checkbox"
                id="profileAutoConnect"
                name="autoConnect"
                ${autoConnect ? 'checked' : ''}
              />
              <span>Auto-connect on startup</span>
            </label>
          </div>

          <div class="form-test-result" id="testResult"></div>

          <div class="connection-profile-form-footer">
            <button type="button" class="btn-test" id="btnTest">🧪 Test Connection</button>
            <div class="form-actions">
              <button type="button" class="btn-cancel">Cancel</button>
              <button type="submit" class="btn-save">Save</button>
            </div>
          </div>
        </form>
      </div>
    `;

    this.attachEventListeners();

    // Focus the name input
    const nameInput = this.modal.querySelector('#profileName') as HTMLInputElement;
    if (nameInput) {
      setTimeout(() => nameInput.focus(), 100);
    }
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

    // Cancel button
    const cancelBtn = this.modal.querySelector('.btn-cancel');
    if (cancelBtn) {
      cancelBtn.addEventListener('click', () => this.hide());
    }

    // Test button
    const testBtn = this.modal.querySelector('#btnTest');
    if (testBtn) {
      testBtn.addEventListener('click', () => this.handleTest());
    }

    // Form submission
    const form = this.modal.querySelector('#connectionProfileForm') as HTMLFormElement;
    if (form) {
      form.addEventListener('submit', (e) => {
        e.preventDefault();
        this.handleSubmit();
      });
    }

    // Real-time URL validation
    const urlInput = this.modal.querySelector('#profileBaseUrl') as HTMLInputElement;
    if (urlInput) {
      urlInput.addEventListener('input', () => {
        const errorDiv = this.modal!.querySelector('#urlError');
        if (errorDiv) {
          const validation = validateBaseUrl(urlInput.value);
          if (validation === true) {
            errorDiv.textContent = '';
            urlInput.classList.remove('error');
          } else {
            errorDiv.textContent = validation;
            urlInput.classList.add('error');
          }
        }
      });
    }
  }

  /**
   * Handle test connection
   */
  private async handleTest(): Promise<void> {
    const form = this.modal!.querySelector('#connectionProfileForm') as HTMLFormElement;
    const formData = new FormData(form);
    const baseUrl = (formData.get('baseUrl') as string).trim();

    // Validate URL
    const validation = validateBaseUrl(baseUrl);
    if (validation !== true) {
      this.showTestResult('error', validation);
      return;
    }

    // Show testing state
    const testBtn = this.modal!.querySelector('#btnTest') as HTMLButtonElement;
    const originalText = testBtn.textContent;
    testBtn.disabled = true;
    testBtn.textContent = '⏳ Testing...';
    this.showTestResult('info', 'Testing connection...');

    try {
      const result = await testConnection({
        id: 'test',
        name: 'Test',
        baseUrl,
        createdAt: Date.now(),
      });

      if (result.success) {
        const versionText = result.version ? ` (v${result.version})` : '';
        this.showTestResult(
          'success',
          `✅ Connection successful! Latency: ${result.latency}ms${versionText}`
        );
      } else {
        this.showTestResult('error', `❌ Connection failed: ${result.error}`);
      }
    } catch (error) {
      this.showTestResult('error', `❌ Connection failed: ${error instanceof Error ? error.message : 'Unknown error'}`);
    } finally {
      testBtn.disabled = false;
      testBtn.textContent = originalText || '🧪 Test Connection';
    }
  }

  /**
   * Show test result
   */
  private showTestResult(type: 'success' | 'error' | 'info', message: string): void {
    const resultDiv = this.modal!.querySelector('#testResult');
    if (resultDiv) {
      resultDiv.className = `form-test-result ${type}`;
      resultDiv.textContent = message;
    }
  }

  /**
   * Handle form submission
   */
  private handleSubmit(): void {
    const form = this.modal!.querySelector('#connectionProfileForm') as HTMLFormElement;
    const formData = new FormData(form);

    const name = (formData.get('name') as string).trim();
    const baseUrl = (formData.get('baseUrl') as string).trim();
    const description = (formData.get('description') as string).trim();
    const autoConnect = formData.get('autoConnect') === 'on';

    // Validate URL
    const validation = validateBaseUrl(baseUrl);
    if (validation !== true) {
      this.showTestResult('error', validation);
      return;
    }

    // Create or update profile
    let profile: ConnectionProfile;
    if (this.editingProfile) {
      // Update existing profile
      this.connectionManager.updateProfile(this.editingProfile.id, {
        name,
        baseUrl,
        description,
        autoConnect,
      });
      profile = this.connectionManager.getProfile(this.editingProfile.id)!;
    } else {
      // Create new profile
      profile = this.connectionManager.addProfile({
        name,
        baseUrl,
        description,
        autoConnect,
      });
    }

    this.hide();
    this.onSave(profile);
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
   * Destroy the form
   */
  destroy(): void {
    if (this.modal) {
      this.modal.remove();
      this.modal = null;
    }
  }
}
