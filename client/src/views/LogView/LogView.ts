import { View } from '../View';
import { SensorData } from '../../types';

/**
 * Log viewer for streaming web server logs
 */
export class LogView implements View {
  private container: HTMLElement;
  private logContainer: HTMLElement;
  private ws: WebSocket | null = null;
  private isActive = false;
  private isPaused = false;
  private autoScroll = true;
  private maxLines = 1000;
  private logLines: string[] = [];

  constructor(container: HTMLElement) {
    this.container = container;
    this.container.style.display = 'none';

    // Create log viewer UI
    this.container.innerHTML = `
      <div style="display: flex; flex-direction: column; height: 100%; background: #0a0e27; font-family: 'Courier New', monospace;">
        <!-- Controls -->
        <div style="display: flex; gap: 10px; padding: 10px; background: #151b35; border-bottom: 2px solid #667eea;">
          <button id="logPauseBtn" style="padding: 8px 16px; background: #667eea; color: white; border: none; border-radius: 4px; cursor: pointer; font-family: monospace; font-size: 12px;">
            Pause
          </button>
          <button id="logClearBtn" style="padding: 8px 16px; background: #dc2626; color: white; border: none; border-radius: 4px; cursor: pointer; font-family: monospace; font-size: 12px;">
            Clear
          </button>
          <button id="logDownloadBtn" style="padding: 8px 16px; background: #059669; color: white; border: none; border-radius: 4px; cursor: pointer; font-family: monospace; font-size: 12px;">
            Download
          </button>
          <label style="display: flex; align-items: center; gap: 5px; color: #a0a0a0; font-size: 12px; margin-left: auto;">
            <input type="checkbox" id="logAutoScrollChk" checked>
            Auto-scroll
          </label>
          <span id="logStatus" style="display: flex; align-items: center; color: #4ade80; font-size: 12px;">
            ● Connected
          </span>
        </div>

        <!-- Log content -->
        <div id="logContent" style="flex: 1; overflow-y: auto; padding: 10px; font-size: 12px; line-height: 1.5; color: #e0e0e0; background: #0a0e27;">
          <div style="color: #667eea;">Connecting to log stream...</div>
        </div>
      </div>
    `;

    this.logContainer = this.container.querySelector('#logContent')!;

    // Setup event listeners
    this.setupEventListeners();
  }

  private setupEventListeners(): void {
    const pauseBtn = this.container.querySelector('#logPauseBtn') as HTMLButtonElement;
    const clearBtn = this.container.querySelector('#logClearBtn') as HTMLButtonElement;
    const downloadBtn = this.container.querySelector('#logDownloadBtn') as HTMLButtonElement;
    const autoScrollChk = this.container.querySelector('#logAutoScrollChk') as HTMLInputElement;

    pauseBtn?.addEventListener('click', () => {
      this.isPaused = !this.isPaused;
      pauseBtn.textContent = this.isPaused ? 'Resume' : 'Pause';
      pauseBtn.style.background = this.isPaused ? '#fbbf24' : '#667eea';
    });

    clearBtn?.addEventListener('click', () => {
      this.clearLogs();
    });

    downloadBtn?.addEventListener('click', () => {
      this.downloadLogs();
    });

    autoScrollChk?.addEventListener('change', () => {
      this.autoScroll = autoScrollChk.checked;
    });
  }

  private connectWebSocket(): void {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws/logs`;

    this.ws = new WebSocket(wsUrl);

    this.ws.onopen = () => {
      this.updateStatus('Connected', '#4ade80');
      this.addLogLine('[LogView] Connected to log stream', '#667eea');
    };

    this.ws.onmessage = (event) => {
      if (!this.isPaused) {
        try {
          const data = JSON.parse(event.data);
          if (data.log) {
            this.addLogLine(data.log);
          }
        } catch (e) {
          // If not JSON, treat as plain text log line
          this.addLogLine(event.data);
        }
      }
    };

    this.ws.onerror = (error) => {
      console.error('Log WebSocket error:', error);
      this.updateStatus('Error', '#dc2626');
      this.addLogLine('[LogView] WebSocket error', '#dc2626');
    };

    this.ws.onclose = () => {
      this.updateStatus('Disconnected', '#fbbf24');
      this.addLogLine('[LogView] Disconnected from log stream', '#fbbf24');

      // Attempt to reconnect after 3 seconds if still active
      if (this.isActive) {
        setTimeout(() => {
          if (this.isActive) {
            this.addLogLine('[LogView] Attempting to reconnect...', '#667eea');
            this.connectWebSocket();
          }
        }, 3000);
      }
    };
  }

  private addLogLine(line: string, color?: string): void {
    // Add to buffer
    this.logLines.push(line);

    // Limit buffer size
    if (this.logLines.length > this.maxLines) {
      this.logLines.shift();
      // Rebuild entire log display
      this.rebuildLogDisplay();
      return;
    }

    // Append new line
    const lineElement = document.createElement('div');
    lineElement.textContent = line;
    if (color) {
      lineElement.style.color = color;
    }

    // Color-code log levels
    if (line.includes('[ERROR]') || line.includes('Error') || line.includes('Failed')) {
      lineElement.style.color = '#ef4444';
    } else if (line.includes('[WARN]') || line.includes('Warning')) {
      lineElement.style.color = '#fbbf24';
    } else if (line.includes('[DEBUG]')) {
      lineElement.style.color = '#a0a0a0';
    } else if (line.includes('[INFO]') || line.includes('✓')) {
      lineElement.style.color = '#4ade80';
    }

    this.logContainer.appendChild(lineElement);

    // Auto-scroll to bottom
    if (this.autoScroll) {
      this.logContainer.scrollTop = this.logContainer.scrollHeight;
    }
  }

  private rebuildLogDisplay(): void {
    this.logContainer.innerHTML = '';
    this.logLines.forEach(line => {
      const lineElement = document.createElement('div');
      lineElement.textContent = line;

      // Color-code log levels
      if (line.includes('[ERROR]') || line.includes('Error') || line.includes('Failed')) {
        lineElement.style.color = '#ef4444';
      } else if (line.includes('[WARN]') || line.includes('Warning')) {
        lineElement.style.color = '#fbbf24';
      } else if (line.includes('[DEBUG]')) {
        lineElement.style.color = '#a0a0a0';
      } else if (line.includes('[INFO]') || line.includes('✓')) {
        lineElement.style.color = '#4ade80';
      } else if (line.includes('[LogView]')) {
        lineElement.style.color = '#667eea';
      }

      this.logContainer.appendChild(lineElement);
    });

    if (this.autoScroll) {
      this.logContainer.scrollTop = this.logContainer.scrollHeight;
    }
  }

  private clearLogs(): void {
    this.logLines = [];
    this.logContainer.innerHTML = '<div style="color: #667eea;">Logs cleared</div>';
  }

  private downloadLogs(): void {
    const logText = this.logLines.join('\n');
    const blob = new Blob([logText], { type: 'text/plain' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `frodobot-logs-${new Date().toISOString()}.txt`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }

  private updateStatus(status: string, color: string): void {
    const statusEl = this.container.querySelector('#logStatus') as HTMLElement;
    if (statusEl) {
      statusEl.innerHTML = `● ${status}`;
      statusEl.style.color = color;
    }
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';
    this.connectWebSocket();
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';

    // Close WebSocket connection
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
  }

  public onDataUpdate(_data: SensorData): void {
    // LogView doesn't need sensor data updates
  }

  public dispose(): void {
    this.onDeactivate();
    this.logLines = [];
  }
}
