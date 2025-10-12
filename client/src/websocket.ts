import type { SensorData } from './types';

export class WebSocketConnection {
  private ws: WebSocket | null = null;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private isConnecting = false;
  private currentHz: number;
  private onDataCallback: (data: SensorData) => void;
  private onStatusCallback: (connected: boolean) => void;

  constructor(
    hz: number,
    onData: (data: SensorData) => void,
    onStatus: (connected: boolean) => void
  ) {
    this.currentHz = hz;
    this.onDataCallback = onData;
    this.onStatusCallback = onStatus;
  }

  public connect(): void {
    // Prevent multiple simultaneous connections
    if (this.isConnecting || (this.ws && this.ws.readyState === WebSocket.OPEN)) {
      return;
    }

    this.isConnecting = true;
    this.onStatusCallback(false);

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws?hz=${this.currentHz}`;

    this.ws = new WebSocket(wsUrl);

    this.ws.onopen = () => {
      console.log('WebSocket connected');
      this.isConnecting = false;
      this.onStatusCallback(true);

      // Clear any pending reconnect
      if (this.reconnectTimer) {
        clearTimeout(this.reconnectTimer);
        this.reconnectTimer = null;
      }
    };

    this.ws.onmessage = (event) => {
      const data = JSON.parse(event.data);

      // Check if this is a command response (has success/error fields)
      if ('success' in data || 'error' in data) {
        // Command response - log it but don't pass to data callback
        if (data.success) {
          console.log('✓ Command response:', data.message || 'Success');
        } else {
          console.error('✗ Command failed:', data.error || 'Unknown error');
        }
        return;
      }

      // Regular sensor data - pass to callback
      this.onDataCallback(data as SensorData);
    };

    this.ws.onerror = (error) => {
      console.error('WebSocket error:', error);
      this.isConnecting = false;
    };

    this.ws.onclose = () => {
      console.log('WebSocket disconnected');
      this.isConnecting = false;
      this.onStatusCallback(false);

      // Clear any existing timer
      if (this.reconnectTimer) {
        clearTimeout(this.reconnectTimer);
      }

      // Reconnect after 2 seconds
      this.reconnectTimer = setTimeout(() => this.connect(), 2000);
    };
  }

  public disconnect(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }

    if (this.ws) {
      this.ws.onclose = null;
      this.ws.close();
      this.ws = null;
    }

    this.isConnecting = false;
  }

  public updateHz(hz: number): void {
    this.currentHz = hz;
    this.disconnect();
    setTimeout(() => this.connect(), 100);
  }

  public sendCommand(type: string, data: any = {}): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      console.error('WebSocket not connected, cannot send command');
      return;
    }

    const command = {
      type: type,
      data: data
    };

    try {
      this.ws.send(JSON.stringify(command));
      console.log('Sent command:', type, data);
    } catch (error) {
      console.error('Failed to send command:', error);
    }
  }
}
