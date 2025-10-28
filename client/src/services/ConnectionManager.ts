import type { ConnectionProfile, ConnectionState } from '../types';

/**
 * LocalStorage manager for connection profiles
 */
class LocalStorageManager {
  private static readonly PROFILES_KEY = 'frodobot-connection-profiles';
  private static readonly LAST_CONNECTION_KEY = 'frodobot-last-connection-id';
  private static readonly AUTO_CONNECT_KEY = 'frodobot-auto-connect-enabled';

  static saveProfiles(profiles: ConnectionProfile[]): void {
    try {
      localStorage.setItem(this.PROFILES_KEY, JSON.stringify(profiles));
    } catch (error) {
      console.error('Failed to save profiles to localStorage:', error);
    }
  }

  static loadProfiles(): ConnectionProfile[] {
    try {
      const data = localStorage.getItem(this.PROFILES_KEY);
      if (!data) return [];
      return JSON.parse(data) as ConnectionProfile[];
    } catch (error) {
      console.error('Failed to load profiles from localStorage:', error);
      return [];
    }
  }

  static saveLastConnectionId(id: string | null): void {
    try {
      if (id === null) {
        localStorage.removeItem(this.LAST_CONNECTION_KEY);
      } else {
        localStorage.setItem(this.LAST_CONNECTION_KEY, id);
      }
    } catch (error) {
      console.error('Failed to save last connection ID:', error);
    }
  }

  static loadLastConnectionId(): string | null {
    try {
      return localStorage.getItem(this.LAST_CONNECTION_KEY);
    } catch (error) {
      console.error('Failed to load last connection ID:', error);
      return null;
    }
  }

  static saveAutoConnectEnabled(enabled: boolean): void {
    try {
      localStorage.setItem(this.AUTO_CONNECT_KEY, JSON.stringify(enabled));
    } catch (error) {
      console.error('Failed to save auto-connect setting:', error);
    }
  }

  static loadAutoConnectEnabled(): boolean {
    try {
      const data = localStorage.getItem(this.AUTO_CONNECT_KEY);
      if (!data) return true; // Default to enabled
      return JSON.parse(data) as boolean;
    } catch (error) {
      console.error('Failed to load auto-connect setting:', error);
      return true; // Default to enabled
    }
  }
}

/**
 * Generate WebSocket URL from base HTTP URL
 */
export function getWebSocketUrl(baseUrl: string, hz: number): string {
  const url = new URL(baseUrl);
  const protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${url.host}/ws?hz=${hz}`;
}

/**
 * Generate HTTP API URL from base URL and path
 */
export function getApiUrl(baseUrl: string, path: string): string {
  // Ensure path starts with /
  if (!path.startsWith('/')) {
    path = '/' + path;
  }
  return `${baseUrl}${path}`;
}

/**
 * Validate base URL format
 */
export function validateBaseUrl(baseUrl: string): true | string {
  try {
    const url = new URL(baseUrl);

    // Must be http or https
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      return 'URL must start with http:// or https://';
    }

    // Must have a host
    if (!url.host) {
      return 'URL must include a hostname or IP address';
    }

    // Should not have a path (except /)
    if (url.pathname && url.pathname !== '/') {
      return 'URL should not include a path (base URL only)';
    }

    return true;
  } catch (error) {
    return 'Invalid URL format';
  }
}

/**
 * Generate a simple UUID v4
 */
function generateUUID(): string {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

/**
 * Test if a connection profile is valid and reachable
 */
export async function testConnection(profile: ConnectionProfile): Promise<{
  success: boolean;
  latency?: number;
  version?: string;
  error?: string;
}> {
  const startTime = Date.now();

  try {
    const response = await fetch(getApiUrl(profile.baseUrl, '/api/status'), {
      method: 'GET',
      headers: { Accept: 'application/json' },
      signal: AbortSignal.timeout(5000), // 5 second timeout
    });

    if (!response.ok) {
      return {
        success: false,
        error: `HTTP ${response.status}: ${response.statusText}`,
      };
    }

    await response.json(); // Verify response is valid JSON
    const latency = Date.now() - startTime;

    // Try to get version info
    let version: string | undefined;
    try {
      const versionResponse = await fetch(getApiUrl(profile.baseUrl, '/api/version'));
      if (versionResponse.ok) {
        const versionData = await versionResponse.json();
        version = versionData.version;
      }
    } catch (error) {
      // Version endpoint optional
    }

    return {
      success: true,
      latency,
      version,
    };
  } catch (error) {
    return {
      success: false,
      error: error instanceof Error ? error.message : 'Connection failed',
    };
  }
}

/**
 * Attempt to auto-detect if dashboard is served from a Frodobot device
 */
export async function autoDetectConnection(): Promise<ConnectionProfile | null> {
  // Try to connect to same host dashboard is served from
  const baseUrl = `${window.location.protocol}//${window.location.host}`;

  // Skip auto-detect if running on dev server (localhost, 127.0.0.1, or typical dev ports)
  const isDevServer =
    window.location.hostname === 'localhost' ||
    window.location.hostname === '127.0.0.1' ||
    window.location.port === '5173' || // Vite default
    window.location.port === '3001' || // Alternative dev port
    window.location.port === '8080'; // Another common dev port

  if (isDevServer) {
    console.log('Running on dev server, skipping auto-detection');
    return null;
  }

  try {
    // Test if /api/status endpoint exists and returns valid data
    const response = await fetch(`${baseUrl}/api/status`, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      signal: AbortSignal.timeout(5000), // 5 second timeout
    });

    if (!response.ok) {
      return null;
    }

    const data = await response.json();

    // Verify this is actually a Frodobot server
    if (data && (data.status === 'ok' || data.time)) {
      return {
        id: 'auto-detected',
        name: 'Current Host (auto-detected)',
        baseUrl,
        description: 'Automatically detected from current host',
        autoConnect: true,
        createdAt: Date.now(),
      };
    }
  } catch (error) {
    // Not a frodobot server, or network error
    console.log('Auto-detection failed:', error);
  }

  return null;
}

/**
 * Connection Manager - manages connection profiles and state
 */
export class ConnectionManager {
  private profiles: ConnectionProfile[] = [];
  private currentProfile: ConnectionProfile | null = null;
  private connectionState: ConnectionState = { status: 'disconnected' };
  private statusCallbacks: Set<(state: ConnectionState) => void> = new Set();

  constructor() {
    this.loadProfiles();
  }

  /**
   * Load profiles from localStorage
   */
  loadProfiles(): void {
    this.profiles = LocalStorageManager.loadProfiles();
    console.log(`Loaded ${this.profiles.length} connection profiles`);
  }

  /**
   * Save profiles to localStorage
   */
  saveProfiles(): void {
    LocalStorageManager.saveProfiles(this.profiles);
  }

  /**
   * Add a new connection profile
   */
  addProfile(profile: Omit<ConnectionProfile, 'id' | 'createdAt'>): ConnectionProfile {
    const newProfile: ConnectionProfile = {
      ...profile,
      id: generateUUID(),
      createdAt: Date.now(),
    };

    this.profiles.push(newProfile);
    this.saveProfiles();

    console.log('Added new connection profile:', newProfile.name);
    return newProfile;
  }

  /**
   * Update an existing connection profile
   */
  updateProfile(id: string, updates: Partial<ConnectionProfile>): void {
    const index = this.profiles.findIndex((p) => p.id === id);
    if (index === -1) {
      console.error('Profile not found:', id);
      return;
    }

    // Don't allow changing id or createdAt
    const { id: _, createdAt: __, ...safeUpdates } = updates as any;

    this.profiles[index] = {
      ...this.profiles[index],
      ...safeUpdates,
    };

    this.saveProfiles();
    console.log('Updated connection profile:', this.profiles[index].name);

    // If updating current profile, update state
    if (this.currentProfile?.id === id) {
      this.currentProfile = this.profiles[index];
      this.updateConnectionState({ currentProfile: this.currentProfile });
    }
  }

  /**
   * Delete a connection profile
   */
  deleteProfile(id: string): void {
    const index = this.profiles.findIndex((p) => p.id === id);
    if (index === -1) {
      console.error('Profile not found:', id);
      return;
    }

    const profileName = this.profiles[index].name;
    this.profiles.splice(index, 1);
    this.saveProfiles();

    console.log('Deleted connection profile:', profileName);

    // If deleting current profile, disconnect
    if (this.currentProfile?.id === id) {
      this.disconnect();
    }

    // Clear from last connection if it was the last used
    const lastId = LocalStorageManager.loadLastConnectionId();
    if (lastId === id) {
      LocalStorageManager.saveLastConnectionId(null);
    }
  }

  /**
   * Get a profile by ID
   */
  getProfile(id: string): ConnectionProfile | undefined {
    return this.profiles.find((p) => p.id === id);
  }

  /**
   * Get all profiles
   */
  getAllProfiles(): ConnectionProfile[] {
    return [...this.profiles]; // Return copy to prevent external mutation
  }

  /**
   * Connect to a profile
   */
  async connect(profileId: string): Promise<void> {
    const profile = this.getProfile(profileId);
    if (!profile) {
      throw new Error(`Profile not found: ${profileId}`);
    }

    console.log('Connecting to profile:', profile.name);

    this.currentProfile = profile;
    this.updateConnectionState({
      status: 'connecting',
      currentProfile: profile,
      error: undefined,
    });

    // Mark as last used
    this.markAsLastUsed(profileId);
  }

  /**
   * Disconnect from current profile
   */
  disconnect(): void {
    console.log('Disconnecting from profile:', this.currentProfile?.name);

    this.currentProfile = null;
    this.updateConnectionState({
      status: 'disconnected',
      currentProfile: undefined,
      error: undefined,
    });
  }

  /**
   * Get current profile
   */
  getCurrentProfile(): ConnectionProfile | null {
    return this.currentProfile;
  }

  /**
   * Get connection state
   */
  getConnectionState(): ConnectionState {
    return { ...this.connectionState }; // Return copy
  }

  /**
   * Update connection state and notify callbacks
   */
  updateConnectionState(updates: Partial<ConnectionState>): void {
    this.connectionState = {
      ...this.connectionState,
      ...updates,
    };

    // Notify all callbacks
    this.statusCallbacks.forEach((callback) => {
      try {
        callback(this.getConnectionState());
      } catch (error) {
        console.error('Error in status callback:', error);
      }
    });
  }

  /**
   * Get last used profile
   */
  getLastUsedProfile(): ConnectionProfile | null {
    const lastId = LocalStorageManager.loadLastConnectionId();
    if (!lastId) return null;

    return this.getProfile(lastId) || null;
  }

  /**
   * Mark a profile as last used
   */
  markAsLastUsed(profileId: string): void {
    const profile = this.getProfile(profileId);
    if (!profile) return;

    // Update profile's lastUsed timestamp
    this.updateProfile(profileId, { lastUsed: Date.now() });

    // Save as last connection
    LocalStorageManager.saveLastConnectionId(profileId);
  }

  /**
   * Register a callback for connection state changes
   */
  onStatusChange(callback: (state: ConnectionState) => void): void {
    this.statusCallbacks.add(callback);
  }

  /**
   * Unregister a callback for connection state changes
   */
  offStatusChange(callback: (state: ConnectionState) => void): void {
    this.statusCallbacks.delete(callback);
  }

  /**
   * Check if auto-connect is enabled
   */
  isAutoConnectEnabled(): boolean {
    return LocalStorageManager.loadAutoConnectEnabled();
  }

  /**
   * Set auto-connect enabled/disabled
   */
  setAutoConnectEnabled(enabled: boolean): void {
    LocalStorageManager.saveAutoConnectEnabled(enabled);
  }
}
