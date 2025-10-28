import type { SensorData } from './types';
import { decode, encode } from '@msgpack/msgpack';

// Simple recursive normalization: convert undefined to null throughout the object
function normalizeSensorData(data: any): any {
  if (data === undefined) return null;
  if (data === null || typeof data !== 'object') return data;

  if (Array.isArray(data)) {
    return data.map(normalizeSensorData);
  }

  const normalized: any = {};
  for (const key in data) {
    normalized[key] = normalizeSensorData(data[key]);
  }
  return normalized;
}

export class WebSocketConnection {
  private ws: WebSocket | null = null;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private pingTimer: ReturnType<typeof setInterval> | null = null;
  private isConnecting = false;
  private baseUrl: string;
  private currentHz: number;
  private currentLatency: number = 0;
  private pendingPings: Map<string, number> = new Map(); // Map of ping ID -> send timestamp
  private onDataCallback: (data: SensorData) => void;
  private onStatusCallback: (connected: boolean) => void;
  private onLatencyCallback: (latency: number) => void;
  private commandCallbacks: Map<string, (response: any) => void> = new Map();

  constructor(
    baseUrl: string,
    hz: number,
    onData: (data: SensorData) => void,
    onStatus: (connected: boolean) => void,
    onLatency: (latency: number) => void
  ) {
    this.baseUrl = baseUrl;
    this.currentHz = hz;
    this.onDataCallback = onData;
    this.onStatusCallback = onStatus;
    this.onLatencyCallback = onLatency;
  }

  public connect(): void {
    // Prevent multiple simultaneous connections
    if (this.isConnecting || (this.ws && this.ws.readyState === WebSocket.OPEN)) {
      return;
    }

    this.isConnecting = true;
    this.onStatusCallback(false);

    // Generate WebSocket URL from base URL
    const url = new URL(this.baseUrl);
    const protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${url.host}/ws?hz=${this.currentHz}`;

    this.ws = new WebSocket(wsUrl);
    this.ws.binaryType = 'arraybuffer'; // Receive binary data as ArrayBuffer

    this.ws.onopen = () => {
      console.log('WebSocket connected');
      this.isConnecting = false;
      this.onStatusCallback(true);

      // Clear any pending reconnect
      if (this.reconnectTimer) {
        clearTimeout(this.reconnectTimer);
        this.reconnectTimer = null;
      }

      // Start periodic ping to measure latency (every 2 seconds)
      this.startPingTimer();
    };

    this.ws.onmessage = (event) => {
      try {
        // Decode msgpack binary data (event.data is ArrayBuffer due to binaryType setting)
        const arrayBuffer = event.data as ArrayBuffer;
        const data = decode(new Uint8Array(arrayBuffer)) as any;

        // Check if this is a command response (has success/error fields)
        if ('success' in data || 'error' in data) {
          // Check if this is a pong response with ID
          if (data.message === 'pong' && data.data && data.data.id) {
            const pingId = data.data.id;
            const sendTime = this.pendingPings.get(pingId);

            if (sendTime !== undefined) {
              const latency = Date.now() - sendTime;
              this.currentLatency = latency;
              this.onLatencyCallback(latency);
              this.pendingPings.delete(pingId);
            }
            return;
          }

          // Command response - log it (skip logging pings)
          if (data.message !== 'pong') {
            if (data.success) {
              console.log('✓ Command response:', data.message || 'Success');
            } else {
              console.error('✗ Command failed:', data.error || 'Unknown error');
            }
          }

          // Check for command-specific callbacks
          if (data.message && data.message.includes('Microphone')) {
            const callback = this.commandCallbacks.get('test_mic');
            if (callback) {
              callback(data);
              this.commandCallbacks.delete('test_mic');
            }
          } else if (data.message && data.message.includes('Speaker')) {
            const callback = this.commandCallbacks.get('test_speaker');
            if (callback) {
              callback(data);
              this.commandCallbacks.delete('test_speaker');
            }
          } else if (data.message && data.message.includes('bitrate')) {
            const callback = this.commandCallbacks.get('set_bitrate');
            if (callback) {
              callback(data);
              this.commandCallbacks.delete('set_bitrate');
            }
          }
          return;
        }

        // Regular sensor data - normalize and pass to callback
        const normalizedData = normalizeSensorData(data);
        this.onDataCallback(normalizedData as SensorData);
      } catch (error) {
        console.error('Failed to decode msgpack message:', error);
      }
    };

    this.ws.onerror = (error) => {
      console.error('WebSocket error:', error);
      this.isConnecting = false;
    };

    this.ws.onclose = () => {
      console.log('WebSocket disconnected');
      this.isConnecting = false;
      this.onStatusCallback(false);

      // Stop ping timer
      this.stopPingTimer();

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

    // Stop ping timer
    this.stopPingTimer();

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

  public updateBaseUrl(baseUrl: string): void {
    this.baseUrl = baseUrl;
    this.disconnect();
    setTimeout(() => this.connect(), 100);
  }

  public getBaseUrl(): string {
    return this.baseUrl;
  }

  public sendCommand(type: string, data: any = {}, callback?: (response: any) => void): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      console.error('WebSocket not connected, cannot send command');
      return;
    }

    const command = {
      type: type,
      data: data
    };

    // Store callback if provided
    if (callback) {
      this.commandCallbacks.set(type, callback);
    }

    try {
      const msgpackData = encode(command);
      this.ws.send(msgpackData);
      console.log('Sent command:', type, data);
    } catch (error) {
      console.error('Failed to send command:', error);
    }
  }

  private startPingTimer(): void {
    // Clear any existing timer
    this.stopPingTimer();

    // Send first ping immediately
    this.sendPing();

    // Send ping every 2 seconds
    this.pingTimer = setInterval(() => {
      this.sendPing();
    }, 2000);
  }

  private stopPingTimer(): void {
    if (this.pingTimer) {
      clearInterval(this.pingTimer);
      this.pingTimer = null;
    }
    this.pendingPings.clear();
  }

  private sendPing(): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return;
    }

    // Generate random ping ID
    const pingId = Math.random().toString(36).substring(2, 15);

    // Record when we sent this ping
    this.pendingPings.set(pingId, Date.now());

    // Clean up old pings (older than 10 seconds) to prevent memory leak
    const now = Date.now();
    for (const [id, time] of this.pendingPings.entries()) {
      if (now - time > 10000) {
        this.pendingPings.delete(id);
      }
    }

    // Send ping command with ID
    const command = {
      type: 'ping',
      data: { id: pingId }
    };

    try {
      const msgpackData = encode(command);
      this.ws.send(msgpackData);
    } catch (error) {
      console.error('Failed to send ping:', error);
      this.pendingPings.delete(pingId);
    }
  }

  public getLatency(): number {
    return this.currentLatency;
  }
}
