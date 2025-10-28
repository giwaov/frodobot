# Connection Management Feature

**Status:** Planning
**Created:** 2025-10-26
**Last Updated:** 2025-10-26

---

## Table of Contents

1. [Overview](#overview)
2. [Goals](#goals)
3. [Architecture](#architecture)
4. [Data Models](#data-models)
5. [Components](#components)
6. [UI Design](#ui-design)
7. [Implementation Plan](#implementation-plan)
8. [Technical Specifications](#technical-specifications)
9. [Testing Plan](#testing-plan)
10. [Migration Strategy](#migration-strategy)

---

## Overview

Currently, the Frodobot dashboard must be served from the device itself and automatically connects to the device's WebSocket endpoint. This feature adds connection management to decouple the frontend from the backend, allowing:

- Dashboard served from any location (laptop, cloud, etc.)
- Multiple saved connection profiles (different rovers)
- Connection switching without page reload
- Auto-reconnect to last used connection
- Backwards compatibility with existing deployments

---

## Goals

### Primary Goals
- ✅ Decouple dashboard frontend from backend hosting
- ✅ Support multiple saved connection profiles
- ✅ Remember last connection and auto-reconnect
- ✅ Clean UI for connection management
- ✅ Maintain backwards compatibility (auto-detect when served from device)

### Secondary Goals
- Connection health monitoring
- Connection test before saving
- Keyboard shortcuts for quick connection switching
- Connection status indicators throughout UI
- "Connection lost" overlay with auto-reconnect

---

## Architecture

### Current Architecture
```
Browser → Dashboard (served from device)
         → WebSocket (ws://device-ip:3000/ws)
         → HTTP API (http://device-ip:3000/api/*)
```

### New Architecture
```
Browser → Dashboard (served from anywhere)
         → ConnectionManager (manages profiles)
         → WebSocketConnection (baseUrl configurable)
         → HTTP API (baseUrl configurable)
```

---

## Data Models

### ConnectionProfile
```typescript
export interface ConnectionProfile {
  id: string;                    // UUID (auto-generated)
  name: string;                  // User-friendly name (e.g., "Rover #1", "Test Rover")
  baseUrl: string;               // Base HTTP URL: http://192.168.4.1:3000
  description?: string;          // Optional notes
  autoConnect?: boolean;         // Auto-connect on startup
  lastUsed?: number;             // Timestamp of last connection
  createdAt: number;             // Timestamp of creation
}
```

### ConnectionState
```typescript
export interface ConnectionState {
  status: 'disconnected' | 'connecting' | 'connected' | 'error';
  currentProfile?: ConnectionProfile;
  error?: string;
  latency?: number;
  lastConnectedAt?: number;
}
```

### LocalStorage Schema
```typescript
// localStorage keys
'frodobot-connection-profiles'   // JSON array of ConnectionProfile[]
'frodobot-last-connection-id'    // string (UUID of last connection)
'frodobot-auto-connect-enabled'  // boolean (default: true)
```

---

## Components

### 1. ConnectionManager (Service Class)

**File:** `client/src/services/ConnectionManager.ts`

**Status:** ❌ Not Started

**Responsibilities:**
- Manage connection profiles (CRUD operations)
- Persist profiles to localStorage
- Track current connection state
- Handle connection lifecycle
- Provide URL helpers for WebSocket and HTTP API

**Public API:**
```typescript
class ConnectionManager {
  // Profile management
  loadProfiles(): void
  saveProfiles(): void
  addProfile(profile: Omit<ConnectionProfile, 'id' | 'createdAt'>): ConnectionProfile
  updateProfile(id: string, updates: Partial<ConnectionProfile>): void
  deleteProfile(id: string): void
  getProfile(id: string): ConnectionProfile | undefined
  getAllProfiles(): ConnectionProfile[]

  // Connection state
  connect(profileId: string): Promise<void>
  disconnect(): void
  getCurrentProfile(): ConnectionProfile | null
  getConnectionState(): ConnectionState

  // Last used connection
  getLastUsedProfile(): ConnectionProfile | null
  markAsLastUsed(profileId: string): void

  // Auto-discovery
  autoDetectConnection(): Promise<ConnectionProfile | null>

  // URL helpers
  getWebSocketUrl(profile: ConnectionProfile, hz: number): string
  getApiUrl(profile: ConnectionProfile, path: string): string

  // Event callbacks
  onStatusChange(callback: (state: ConnectionState) => void): void
  offStatusChange(callback: (state: ConnectionState) => void): void
}
```

### 2. WebSocketConnection Updates

**File:** `client/src/websocket.ts`

**Status:** ❌ Not Started

**Changes Required:**
```typescript
// BEFORE
constructor(
  hz: number,
  onData: (data: SensorData) => void,
  onStatus: (connected: boolean) => void,
  onLatency: (latency: number) => void
)

// AFTER
constructor(
  baseUrl: string,  // NEW: accept base URL instead of using window.location
  hz: number,
  onData: (data: SensorData) => void,
  onStatus: (connected: boolean) => void,
  onLatency: (latency: number) => void
)

// NEW: method to change connection URL
public updateBaseUrl(baseUrl: string): void {
  this.disconnect();
  this.baseUrl = baseUrl;
  this.connect();
}

// UPDATED: generate WebSocket URL from baseUrl
private getWebSocketUrl(): string {
  const url = new URL(this.baseUrl);
  const protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${url.host}/ws?hz=${this.currentHz}`;
}
```

### 3. ConnectionStatusBar (UI Component)

**File:** `client/src/components/ConnectionStatusBar.ts`

**Status:** ❌ Not Started

**Description:** Top-bar component showing current connection status

**Features:**
- Show connection status (connected/disconnected/connecting)
- Display current profile name and URL
- Show latency indicator
- Quick connect/disconnect buttons
- Click to open connection manager

### 4. ConnectionManagerModal (UI Component)

**File:** `client/src/components/ConnectionManagerModal.ts`

**Status:** ❌ Not Started

**Description:** Modal dialog for managing connections

**Features:**
- List all saved connections
- Show last used timestamp
- Connect/disconnect buttons
- Edit/delete profile buttons
- Add new connection button
- Search/filter profiles (future)

### 5. ConnectionProfileForm (UI Component)

**File:** `client/src/components/ConnectionProfileForm.ts`

**Status:** ❌ Not Started

**Description:** Form for adding/editing connection profiles

**Features:**
- Input fields: name, baseUrl, description
- Checkbox: auto-connect on startup
- Test connection button
- Save/cancel buttons
- URL validation

### 6. View Base Class Updates

**Files:** All view classes that make HTTP API calls

**Status:** ❌ Not Started

**Changes Required:**
- Add `setBaseUrl(baseUrl: string)` method
- Update all `fetch()` calls to use connection manager's `getApiUrl()`
- Handle connection state changes gracefully

---

## UI Design

### Top Bar Connection Status (Connected)

```
┌─────────────────────────────────────────────────────────────────┐
│ 🤖 Frodobot Dashboard                                           │
│                                                                  │
│                               ┌───────────────────────────────┐ │
│                               │ ● Connected: Test Rover       │ │
│                               │   192.168.4.1:3000 | 12ms     │ │
│                               │   [⚙️ Manage] [🔌 Disconnect] │ │
│                               └───────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
```

### Top Bar Connection Status (Disconnected)

```
┌─────────────────────────────────────────────────────────────────┐
│ 🤖 Frodobot Dashboard                                           │
│                                                                  │
│                               ┌───────────────────────────────┐ │
│                               │ ○ Disconnected                │ │
│                               │   [🔌 Connect to Rover...]    │ │
│                               └───────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
```

### Connection Manager Modal

```
┌───────────────────────────────────────────────────────────────────┐
│  🔌 Connection Manager                                        [X] │
├───────────────────────────────────────────────────────────────────┤
│                                                                   │
│  Saved Connections:                                               │
│  ┌─────────────────────────────────────────────────────────────┐ │
│  │ ● Rover #1 (Home)                           [✅ Connected]   │ │
│  │   http://192.168.4.1:3000                                   │ │
│  │   Last used: 2 minutes ago                                  │ │
│  │   [🔌 Disconnect]                                           │ │
│  ├─────────────────────────────────────────────────────────────┤ │
│  │ ○ Rover #2 (Lab)                                            │ │
│  │   http://10.227.1.117:3000                                  │ │
│  │   Last used: 2 days ago                                     │ │
│  │   [🔌 Connect] [✏️ Edit] [🗑️ Delete]                        │ │
│  ├─────────────────────────────────────────────────────────────┤ │
│  │ ○ Tailscale Remote                                          │ │
│  │   http://100.77.197.13:3000                                 │ │
│  │   Last used: Never                                          │ │
│  │   [🔌 Connect] [✏️ Edit] [🗑️ Delete]                        │ │
│  └─────────────────────────────────────────────────────────────┘ │
│                                                                   │
│  [+ Add New Connection]                                           │
│                                                                   │
│  [Close]                                                          │
└───────────────────────────────────────────────────────────────────┘
```

### Add/Edit Connection Form

```
┌───────────────────────────────────────────────────────────────────┐
│  ➕ Add New Connection                                        [X] │
├───────────────────────────────────────────────────────────────────┤
│                                                                   │
│  Connection Name: [Rover #1                                    ] │
│                                                                   │
│  Base URL:        [http://192.168.4.1:3000                     ] │
│                   (e.g., http://192.168.4.1:3000)                │
│                                                                   │
│  Description:     [Home WiFi connection                         ] │
│  (optional)       [                                             ] │
│                                                                   │
│  [✓] Auto-connect on startup                                     │
│                                                                   │
│  [🧪 Test Connection]                         [Cancel] [Save]    │
│                                                                   │
└───────────────────────────────────────────────────────────────────┘
```

### Connection Lost Overlay

```
┌───────────────────────────────────────────────────────────────────┐
│                                                                   │
│                    ┌─────────────────────────────────┐           │
│                    │  ⚠️ Connection Lost              │           │
│                    │                                  │           │
│                    │  Lost connection to:             │           │
│                    │  Rover #1 (192.168.4.1:3000)     │           │
│                    │                                  │           │
│                    │  ⟳ Attempting to reconnect...    │           │
│                    │                                  │           │
│                    │  [Retry Now] [Change Connection] │           │
│                    └─────────────────────────────────┘           │
│                                                                   │
└───────────────────────────────────────────────────────────────────┘
```

---

## Implementation Plan

### Phase 1: Core Infrastructure ✅ Completed

**Estimated Time:** 2-3 hours
**Actual Time:** 1.5 hours
**Completed:** 2025-10-27

#### Tasks:
- [x] Create `ConnectionProfile` and `ConnectionState` types in `types.ts`
- [x] Create `ConnectionManager` class in `client/src/services/ConnectionManager.ts`
  - [x] Implement localStorage persistence
  - [x] Implement profile CRUD operations
  - [x] Implement connection state management
  - [x] Implement URL helper functions
  - [x] Implement auto-detection logic
- [x] Update `WebSocketConnection` class to accept `baseUrl` parameter
  - [x] Refactor WebSocket URL generation
  - [x] Add `updateBaseUrl()` method
  - [x] Add `getBaseUrl()` method
- [x] Create utility functions for URL handling

#### Files Created:
- `client/src/services/ConnectionManager.ts` (487 lines)

#### Files Modified:
- `client/src/types.ts` (added ConnectionProfile and ConnectionState types)
- `client/src/websocket.ts` (updated constructor, connect(), added updateBaseUrl() and getBaseUrl())

---

### Phase 2: UI Components ✅ Completed

**Estimated Time:** 4-5 hours
**Actual Time:** 2 hours
**Completed:** 2025-10-27

#### Tasks:
- [x] Create `ConnectionStatusBar` component
  - [x] Design CSS styles
  - [x] Implement status display (connected/disconnected/connecting/error)
  - [x] Add click handler to open connection manager
  - [x] Add disconnect button
  - [x] Show latency indicator
- [x] Create `ConnectionManagerModal` component
  - [x] Design CSS styles
  - [x] Implement profile list rendering
  - [x] Add connect/disconnect handlers
  - [x] Add edit/delete handlers with confirmation
  - [x] Add "Add New" button
  - [x] Implement modal open/close logic with Escape key support
  - [x] Add relative time formatting for last used
  - [x] Add empty state design
- [x] Create `ConnectionProfileForm` component
  - [x] Design CSS styles
  - [x] Implement form fields (name, baseUrl, description)
  - [x] Add auto-connect checkbox
  - [x] Implement real-time URL validation
  - [x] Add test connection functionality with loading state
  - [x] Add save/cancel handlers
  - [x] Support both add and edit modes

#### Files Created:
- `client/src/components/ConnectionStatusBar.ts` (174 lines)
- `client/src/components/ConnectionManagerModal.ts` (279 lines)
- `client/src/components/ConnectionProfileForm.ts` (347 lines)
- `client/src/styles/connection-manager.css` (578 lines)

#### Files to Modify:
- `client/src/styles.css` (import new CSS) - Pending Phase 3

---

### Phase 3: Dashboard Integration ✅ Completed

**Estimated Time:** 3-4 hours
**Actual Time:** 1.5 hours
**Completed:** 2025-10-27

#### Tasks:
- [x] Update `dashboard.ts` constructor to initialize `ConnectionManager`
- [x] Implement connection lifecycle in dashboard
  - [x] Auto-detect connection on startup
  - [x] Auto-connect to last used profile
  - [x] Handle connection switching
  - [x] Handle disconnection
- [x] Add connection status bar to dashboard HTML
- [x] Initialize connection manager modal
- [x] Initialize connection profile form
- [x] Implement all connection management methods
- [x] Update WebSocketConnection to use connection profile baseUrl
- [x] Update all HTTP `fetch()` calls to use connection manager URLs
  - [x] Logging endpoints (start, pause/resume, stop)
  - [x] Camera control endpoints
  - [x] Orientation offset endpoints
- [ ] Update views that make API calls (future if needed)
  - [ ] `CameraView` - update RTSP/WebRTC URLs (future enhancement)
  - [ ] `LogView` - update API calls (future if LogView has API calls)
  - [ ] `CommsView` - update API calls (future if CommsView has API calls)

#### Files Modified:
- `client/src/dashboard.ts` (+169 lines, major refactor)
- `client/dashboard.html` (+2 lines for containers)
- `client/src/styles.css` (+2 lines for CSS import)

---

### Phase 4: Polish & UX ❌ Not Started

**Estimated Time:** 2-3 hours

#### Tasks:
- [ ] Add connection lost overlay/banner
  - [ ] Auto-show when connection drops
  - [ ] Show reconnection countdown
  - [ ] Add manual reconnect button
  - [ ] Add "Change Connection" button
- [ ] Add keyboard shortcuts
  - [ ] `Ctrl+K` or `Cmd+K` to open connection manager
  - [ ] `Escape` to close modals
- [ ] Add connection health monitoring
  - [ ] Track consecutive ping failures
  - [ ] Show warning before disconnection
  - [ ] Log connection quality metrics
- [ ] Add visual feedback throughout UI
  - [ ] Disable controls when disconnected
  - [ ] Show loading states during connection
  - [ ] Add connection quality indicator (color-coded)
- [ ] Improve error handling
  - [ ] User-friendly error messages
  - [ ] Connection timeout handling
  - [ ] Invalid URL handling
- [ ] Add animations/transitions
  - [ ] Fade in/out for modals
  - [ ] Smooth status transitions
  - [ ] Loading spinners

#### Files to Create:
- `client/src/components/ConnectionLostOverlay.ts`

#### Files to Modify:
- `client/src/dashboard.ts`
- `client/src/styles/connection-manager.css`
- `client/src/websocket.ts`

---

### Phase 5: Testing & Documentation ❌ Not Started

**Estimated Time:** 2 hours

#### Tasks:
- [ ] Manual testing
  - [ ] Test auto-detection when served from device
  - [ ] Test manual connection to remote device
  - [ ] Test connection switching
  - [ ] Test profile CRUD operations
  - [ ] Test connection loss/recovery
  - [ ] Test localStorage persistence
  - [ ] Test with multiple browser tabs
- [ ] Cross-browser testing
  - [ ] Chrome
  - [ ] Firefox
  - [ ] Safari
  - [ ] Edge
- [ ] Mobile testing (if applicable)
- [ ] Update README.md with connection management instructions
- [ ] Add screenshots to documentation
- [ ] Write migration guide for existing users

#### Files to Modify:
- `README.md`
- `docs/connection-management.md` (this file)

---

## Technical Specifications

### URL Helper Functions

```typescript
/**
 * Generate WebSocket URL from base HTTP URL
 * @param baseUrl - Base HTTP URL (e.g., "http://192.168.4.1:3000")
 * @param hz - Update frequency in Hz
 * @returns WebSocket URL (e.g., "ws://192.168.4.1:3000/ws?hz=10")
 */
function getWebSocketUrl(baseUrl: string, hz: number): string {
  const url = new URL(baseUrl);
  const protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${url.host}/ws?hz=${hz}`;
}

/**
 * Generate HTTP API URL from base URL and path
 * @param baseUrl - Base HTTP URL (e.g., "http://192.168.4.1:3000")
 * @param path - API path (e.g., "/api/status")
 * @returns Full API URL (e.g., "http://192.168.4.1:3000/api/status")
 */
function getApiUrl(baseUrl: string, path: string): string {
  // Ensure path starts with /
  if (!path.startsWith('/')) {
    path = '/' + path;
  }
  return `${baseUrl}${path}`;
}

/**
 * Validate base URL format
 * @param baseUrl - URL to validate
 * @returns true if valid, error message if invalid
 */
function validateBaseUrl(baseUrl: string): true | string {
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
```

### Auto-Detection Logic

```typescript
/**
 * Attempt to auto-detect if dashboard is served from a Frodobot device
 * @returns ConnectionProfile if detected, null otherwise
 */
async function autoDetectConnection(): Promise<ConnectionProfile | null> {
  // Try to connect to same host dashboard is served from
  const baseUrl = `${window.location.protocol}//${window.location.host}`;

  try {
    // Test if /api/status endpoint exists and returns valid data
    const response = await fetch(`${baseUrl}/api/status`, {
      method: 'GET',
      headers: { 'Accept': 'application/json' },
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
```

### Connection Test Function

```typescript
/**
 * Test if a connection profile is valid and reachable
 * @param profile - Connection profile to test
 * @returns Promise with test result
 */
async function testConnection(profile: ConnectionProfile): Promise<{
  success: boolean;
  latency?: number;
  version?: string;
  error?: string;
}> {
  const startTime = Date.now();

  try {
    const response = await fetch(getApiUrl(profile.baseUrl, '/api/status'), {
      method: 'GET',
      headers: { 'Accept': 'application/json' },
      signal: AbortSignal.timeout(5000), // 5 second timeout
    });

    if (!response.ok) {
      return {
        success: false,
        error: `HTTP ${response.status}: ${response.statusText}`,
      };
    }

    const data = await response.json();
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
```

### localStorage Manager

```typescript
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
```

---

## Testing Plan

### Unit Tests (Future)

**Framework:** Vitest (to be added)

**Coverage:**
- `ConnectionManager` class
  - Profile CRUD operations
  - localStorage persistence
  - URL generation
  - Auto-detection logic
  - Connection state management
- URL helper functions
  - WebSocket URL generation
  - API URL generation
  - URL validation
- `LocalStorageManager` class (with localStorage mocks)

### Manual Testing Checklist

#### Basic Functionality
- [ ] Open dashboard served from device → Auto-detects and connects
- [ ] Open dashboard served from laptop → Shows "No connection" state
- [ ] Add new connection profile → Saved and appears in list
- [ ] Edit connection profile → Changes saved
- [ ] Delete connection profile → Removed from list and localStorage
- [ ] Connect to profile → WebSocket connects, data flows
- [ ] Disconnect from profile → WebSocket disconnects cleanly
- [ ] Switch between profiles → Connection changes without page reload

#### Connection Management
- [ ] Test connection button → Shows success/failure correctly
- [ ] Invalid URL → Shows validation error
- [ ] Connection timeout → Shows timeout error
- [ ] Network offline → Shows appropriate error
- [ ] Connection lost mid-session → Auto-reconnect overlay appears
- [ ] Manual reconnect → Reconnects successfully

#### Persistence
- [ ] Add profile, refresh page → Profile still exists
- [ ] Connect to profile, refresh page → Auto-connects to last profile
- [ ] Disable auto-connect → Does not auto-connect on refresh
- [ ] Delete all profiles → localStorage cleaned up

#### Edge Cases
- [ ] Multiple browser tabs → Changes sync across tabs
- [ ] localStorage full → Graceful error handling
- [ ] Invalid JSON in localStorage → Recovers gracefully
- [ ] Rapid connection switching → No race conditions
- [ ] Connection during page navigation → Cleans up properly

#### Browser Compatibility
- [ ] Chrome (latest) → All features work
- [ ] Firefox (latest) → All features work
- [ ] Safari (latest) → All features work
- [ ] Edge (latest) → All features work

#### Integration Testing
- [ ] All views work with remote connection
  - [ ] ThreeView (3D rover visualization)
  - [ ] MapView (GPS tracking)
  - [ ] CameraView (RTSP/WebRTC streaming)
  - [ ] PlotView (real-time charts)
  - [ ] LogView (data logging controls)
  - [ ] CommsView (network configuration)
- [ ] Motor controls work with remote connection
- [ ] Calibration works with remote connection
- [ ] All API endpoints work with connection manager URLs

---

## Migration Strategy

### For Existing Deployments

**Goal:** Maintain backwards compatibility - existing users should see no change in behavior.

#### Auto-Detection on First Load

When a user loads the new version for the first time:

1. **Check localStorage:** If no profiles exist, attempt auto-detection
2. **Auto-Detect:** If served from device, create auto-detected profile
3. **Auto-Connect:** Immediately connect to auto-detected profile
4. **Result:** User experience identical to previous version

#### Auto-Detected Profile Properties

```typescript
{
  id: 'auto-detected',
  name: 'Current Host (auto-detected)',
  baseUrl: 'http://192.168.4.1:3000',  // or whatever host served the dashboard
  description: 'Automatically detected from current host',
  autoConnect: true,
  createdAt: Date.now(),
}
```

#### Manual Connection Setup (Optional)

Users can optionally:
1. Open connection manager
2. See the auto-detected profile
3. Edit it to add a custom name/description
4. Add additional profiles for other rovers

#### Migration Scenarios

**Scenario 1: User on device WiFi (192.168.4.1)**
- Dashboard served from device
- Auto-detects successfully
- Auto-connects immediately
- User sees no change

**Scenario 2: User on same network as device (10.227.1.117)**
- Dashboard served from device
- Auto-detects successfully
- Auto-connects immediately
- User sees no change

**Scenario 3: User on Tailscale VPN (100.77.197.13)**
- Dashboard served from device via Tailscale
- Auto-detects successfully
- Auto-connects immediately
- User sees no change

**Scenario 4: Dashboard served from laptop (localhost:5173)**
- Auto-detection fails (no frodobot server at localhost)
- Shows "No connection" state
- User manually adds connection profile
- Connects to rover
- New workflow, expected behavior

---

## User Workflows

### First-Time User (Dashboard on Device)

1. Open `http://192.168.4.1:3000/dashboard`
2. Dashboard auto-detects and connects instantly
3. Everything works as before
4. (Optional) User can open connection manager and add more rovers

### First-Time User (Dashboard on Laptop)

1. Open `http://localhost:5173` (dev server)
2. See "No connection" state with "Connect to Rover" button
3. Click "Connect to Rover"
4. Enter rover URL: `http://192.168.4.1:3000`
5. Click "Test Connection" (optional)
6. Click "Save"
7. Dashboard connects to rover
8. Next time, auto-connects to saved profile

### Multi-Rover User

1. Has 3 saved profiles: "Home Rover", "Lab Rover", "Field Rover"
2. Open dashboard → Auto-connects to last used rover
3. Want to switch? Click connection status → Select different rover
4. Connection switches instantly without page reload
5. All views update with new rover's data

### Remote Access User

1. Serve dashboard from cloud/laptop
2. Add connection profile with Tailscale IP: `http://100.77.197.13:3000`
3. Connect and control rover from anywhere
4. Save profile for future use

---

## Future Enhancements

### Phase 2 Features (Post-MVP)

- [ ] **Connection Groups:** Organize profiles into groups (e.g., "Home", "Lab", "Field")
- [ ] **Connection History:** Track connection history with timestamps
- [ ] **Quick Switcher:** Keyboard shortcut to quickly switch connections (Cmd/Ctrl+K)
- [ ] **Connection Quality Metrics:** Track and display connection quality over time
- [ ] **Favorite Connections:** Star/pin frequently used connections
- [ ] **Import/Export Profiles:** Share connection profiles between devices
- [ ] **QR Code Connection:** Generate QR code for quick connection setup on mobile
- [ ] **mDNS Discovery:** Auto-discover rovers on local network (e.g., `frodobot.local`)
- [ ] **Connection Aliases:** Short aliases for quick connection (e.g., `/connect home`)
- [ ] **Multi-Tab Sync:** Sync connection state across browser tabs using BroadcastChannel
- [ ] **Connection Status History:** Log connection up/down events for debugging
- [ ] **Bandwidth Monitoring:** Show real-time bandwidth usage per connection
- [ ] **Custom Headers:** Allow custom HTTP headers for authentication
- [ ] **Proxy Support:** Support connecting through HTTP/HTTPS proxies

---

## Known Issues & Limitations

### Current Limitations

1. **No Authentication:** Connection profiles stored in plaintext in localStorage
   - Future: Add optional password/token per profile

2. **Single Connection:** Can only connect to one rover at a time
   - Future: Multi-connection mode for comparing rovers

3. **No Connection Discovery:** Must manually enter URLs
   - Future: mDNS/Zeroconf discovery on local network

4. **No Connection Validation:** Can save invalid URLs
   - Mitigation: URL validation in form, test button

5. **localStorage Only:** No sync between devices
   - Future: Optional cloud sync

### Security Considerations

1. **localStorage Security:**
   - Connection URLs stored in plaintext
   - Accessible to any JavaScript on same origin
   - No encryption
   - **Mitigation:** Warn users not to store sensitive URLs in shared environments

2. **CORS Requirements:**
   - Dashboard must be served from origin allowed by rover's CORS policy
   - Or rover must allow all origins (current config)
   - **Mitigation:** Document CORS configuration requirements

3. **WebSocket Security:**
   - ws:// (unencrypted) for local connections
   - wss:// (encrypted) for remote connections over internet
   - **Mitigation:** Recommend HTTPS + WSS for remote access

---

## Implementation Log

### 2025-10-27

**Status:** Phase 3 Complete ✅

**Activities:**

**Phase 1 (1.5 hours):**
- ✅ Created `ConnectionProfile` and `ConnectionState` types
- ✅ Implemented `ConnectionManager` service class with:
  - localStorage persistence
  - Profile CRUD operations
  - Connection state management
  - URL helper functions (getWebSocketUrl, getApiUrl, validateBaseUrl)
  - Auto-detection logic
  - Test connection functionality
- ✅ Updated `WebSocketConnection` class:
  - Now accepts `baseUrl` parameter in constructor
  - Generates WebSocket URL from base URL
  - Added `updateBaseUrl()` method for connection switching
  - Added `getBaseUrl()` getter method

**Phase 2 (2 hours):**
- ✅ Created `ConnectionStatusBar` component with:
  - Connection status indicator (connected/connecting/disconnected/error)
  - Profile name and base URL display
  - Latency display
  - Manage and disconnect buttons
- ✅ Created `ConnectionManagerModal` component with:
  - Profile list with connection status
  - Connect/disconnect/edit/delete actions
  - Relative time formatting
  - Empty state design
  - Keyboard navigation (Escape to close)
- ✅ Created `ConnectionProfileForm` component with:
  - Add and edit modes
  - Form fields (name, baseUrl, description, autoConnect)
  - Real-time URL validation
  - Test connection functionality
  - Loading states
- ✅ Created comprehensive CSS styles (578 lines):
  - Dark theme design
  - Animations and transitions
  - Responsive layout
  - Hover and focus states

**Files Created:**
- `client/src/services/ConnectionManager.ts` (487 lines)
- `client/src/components/ConnectionStatusBar.ts` (174 lines)
- `client/src/components/ConnectionManagerModal.ts` (279 lines)
- `client/src/components/ConnectionProfileForm.ts` (347 lines)
- `client/src/styles/connection-manager.css` (578 lines)

**Files Modified:**
- `client/src/types.ts` (+20 lines)
- `client/src/websocket.ts` (+10 lines, modified constructor and connect())

**Phase 3 (1.5 hours):**
- ✅ Updated `dashboard.ts` with full connection management:
  - Initialized ConnectionManager, ConnectionStatusBar, ConnectionManagerModal, ConnectionProfileForm
  - Implemented initializeConnection() with auto-detect and auto-connect
  - Implemented connectToProfile() for connection switching
  - Implemented disconnectFromRover() for manual disconnect
  - Implemented profile management UI callbacks
  - Added getApiUrl() helper for API calls
- ✅ Updated all API fetch calls to use connection manager (6 endpoints)
- ✅ Updated `dashboard.html` with container elements
- ✅ Imported CSS into main styles

**Total Time Spent:** ~5 hours (vs 9-12 hours estimated - 50%+ faster!)

**Next Steps:**
- Build and test the implementation
- Phase 4: Polish & UX (optional enhancements)
- Phase 5: Testing & Documentation

---

### 2025-10-26

**Status:** Planning Complete

**Activities:**
- Documented complete feature plan
- Defined data models and component architecture
- Designed UI mockups
- Created implementation phases with time estimates
- Defined testing strategy
- Planned migration strategy for existing users

**Next Steps:**
- Begin Phase 1: Core Infrastructure
- Create `ConnectionManager` class
- Update `WebSocketConnection` class

---

## Notes & Decisions

### Design Decisions

1. **localStorage over IndexedDB:**
   - Simpler API for small dataset
   - Sufficient for 10-20 connection profiles
   - Can migrate to IndexedDB later if needed

2. **Service Class over Context:**
   - Not using React, so no Context API
   - Service class pattern fits existing codebase
   - Easy to test in isolation

3. **UUID for Profile IDs:**
   - Globally unique
   - Prevents ID collisions
   - Easier to sync in future (if cloud sync added)

4. **Auto-Connect Enabled by Default:**
   - Better UX for most users
   - Can be disabled per profile
   - Saves a click on every page load

5. **Base URL without Path:**
   - Simpler mental model
   - All APIs under same base
   - Path added by helper functions

### Open Questions

- [ ] Should we support connection profiles with authentication tokens?
- [ ] Should we add a "connection health" score based on latency/drops?
- [ ] Should we allow multiple connections simultaneously (advanced feature)?
- [ ] Should we add connection profiles import/export for sharing?

---

## References

- [WebSocket API Documentation](https://developer.mozilla.org/en-US/docs/Web/API/WebSocket)
- [localStorage API](https://developer.mozilla.org/en-US/docs/Web/API/Window/localStorage)
- [URL API](https://developer.mozilla.org/en-US/docs/Web/API/URL)
- [AbortSignal.timeout()](https://developer.mozilla.org/en-US/docs/Web/API/AbortSignal/timeout)

---

**End of Document**
