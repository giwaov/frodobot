export interface SatelliteSNR {
  prn: number;
  snr: number;
  elevation: number;
  azimuth: number;
}

export interface NetworkInterfaceStats {
  name: string;
  ip: string;
  state: string;
  rx_bytes: number;
  tx_bytes: number;
  rx_packets: number;
  tx_packets: number;
  rx_errors: number;
  tx_errors: number;
  rx_dropped: number;
  tx_dropped: number;
}

export interface SurviveTrackedObject {
  name: string;
  serial: string;
  position: [number, number, number];
  rotation: [number, number, number, number];
  velocity: [number, number, number];
  angular_velocity: [number, number, number];
}

export interface SurvivePoseData {
  timestamp?: number;
  tracker_time?: number;
  tracker_time_us?: number;
  received_at?: string;
  object?: SurviveTrackedObject;
  has_data: boolean;
}

export interface SurviveStatus {
  connected: boolean;
  enabled: boolean;
  host: string;
  port: number;
  last_connected: string;
  last_error: string;
  bytes_received: number;
  last_data_time: string;
  message_rate: number;
  config_received: boolean;
  num_lighthouses: number;
  tracked_objects: number;
}

export interface SensorData {
  battery: number;
  voltage: number;
  current: number;
  power: number;
  signal_level: number;
  orientation: number;
  roll: number;
  pitch: number;
  yaw: number;
  lamp: number;
  speed: number;
  gps_signal: number;
  avg_snr: number;
  snr_values: SatelliteSNR[];
  latitude: number;
  longitude: number;
  altitude: number;
  satellites: number;
  fix_quality: number;
  hdop: number;
  hpe: number;
  gps_heading: number;
  gps_speed: number;
  vibration: number;
  timestamp: number;
  accels: number[][];
  gyros: number[][];
  mags: number[][];
  rpms: number[][];
  odom_x: number;
  odom_y: number;
  odom_theta: number;
  odom_theta_deg: number;
  odom_linear_vel: number;
  odom_angular_vel: number;
  est_x: number;
  est_y: number;
  est_vx: number;
  est_vy: number;
  est_theta: number;
  est_theta_deg: number;
  est_lat: number;
  est_lon: number;
  est_uncertainty: number;
  est_initialized: boolean;
  network: Record<string, NetworkInterfaceStats>;
  wifi: WiFiStatus;
  lte: LTEStatus;
  camera: CameraStatusSummary;
  rtk: RTKStatus;
  log: LogStatus;
  survive: SurviveStatus;
  survive_pose: SurvivePoseData;
}

export interface LogStatus {
  active: boolean;
  paused: boolean;
  record_count: number;
  current_file?: string;
  start_time?: string;
  duration_seconds?: number;
}

export interface RTKStatus {
  connected: boolean;
  enabled: boolean;
  host: string;
  port: number;
  mountpoint: string;
  last_connected: string;
  last_error: string;
  bytes_received: number;
  last_data_time: string;
  rtcm_message_rate: number;
  base_station_lat: number;
  base_station_lon: number;
  base_station_alt: number;
  base_station_dist: number;
  base_station_id: string;
  base_station_found: boolean;
}

export interface YawOffsetResponse {
  success: boolean;
  yaw_offset: number;
  error?: string;
}

export interface OrientationOffsets {
  roll: number;
  pitch: number;
  yaw: number;
}

export interface OrientationOffsetResponse {
  success?: boolean;
  roll: number;
  pitch: number;
  yaw: number;
  error?: string;
}

export interface APConfig {
  ssid: string;
  password: string;
}

export interface APConfigResponse {
  success: boolean;
  config?: APConfig;
  message?: string;
  error?: string;
}

export interface WiFiNetwork {
  ssid: string;
  bssid: string;
  frequency: number;
  signal: number;        // Signal strength in dBm (-100 to 0)
  quality: number;       // Signal quality 0-100%
  flags: string;         // Security flags (WPA2, WPA, WEP, etc.)
  is_secure: boolean;    // Whether network requires password
}

export interface WiFiStatus {
  connected: boolean;
  ssid: string;
  bssid: string;
  ip: string;
  signal: number;        // Signal strength in dBm
  quality: number;       // Signal quality 0-100%
  link_speed: number;    // Mbps
  frequency: number;     // MHz
  state: string;         // COMPLETED, SCANNING, INACTIVE, etc.
}

export interface WiFiConfig {
  ssid: string;
  password: string;
  key_mgmt: string;      // WPA-PSK, WPA-EAP, NONE
}

export interface WiFiScanResponse {
  success: boolean;
  networks?: WiFiNetwork[];
  error?: string;
}

export interface WiFiConnectResponse {
  success: boolean;
  message?: string;
  error?: string;
}

export interface LTEStatus {
  connected: boolean;
  registered: boolean;
  sim_present: boolean;     // Whether SIM card is present
  ip_address: string;
  signal_strength: number;  // Signal strength in dBm
  signal_quality: number;   // Signal quality 0-100%
  network_type: string;     // 2G, 3G, 4G
  operator: string;         // Network operator name
  imei: string;             // Modem IMEI
  iccid: string;            // SIM card ICCID
  apn: string;              // Current APN
  data_usage_tx: number;    // Transmitted bytes
  data_usage_rx: number;    // Received bytes
}

export interface LTEConfig {
  apn: string;
  username: string;
  password: string;
  auto_connect: boolean;
}

export interface LTEConfigResponse {
  success: boolean;
  config?: LTEConfig;
  message?: string;
  error?: string;
}

export interface CameraStreamStatus {
  id: number;
  url: string;
  active: boolean;
  width: number;
  height: number;
  fps: number;
  bitrate_kbps: number;
  data_rate_kbps?: number;
  frames_sent?: number;
  bytes_sent?: number;
  clients?: number;
}

export interface CameraStatusSummary {
  daemon_running: boolean;
  active_streams: number;
  total_clients: number;
  streams?: CameraStreamStatus[];
}

export const FixQualityNames: Record<number, string> = {
  0: 'Invalid',
  1: 'GPS',
  2: 'DGPS',
  4: 'RTK Fixed',
  5: 'RTK Float',
};

export const FixQualityColors: Record<number, string> = {
  0: '#ef4444',
  1: '#fbbf24',
  2: '#60a5fa',
  4: '#4ade80',
  5: '#22c55e',
};

// Connection Management Types
export interface ConnectionProfile {
  id: string;                    // UUID (auto-generated)
  name: string;                  // User-friendly name (e.g., "Rover #1", "Test Rover")
  baseUrl: string;               // Base HTTP URL: http://192.168.4.1:3000
  description?: string;          // Optional notes
  autoConnect?: boolean;         // Auto-connect on startup
  lastUsed?: number;             // Timestamp of last connection
  createdAt: number;             // Timestamp of creation
}

export interface ConnectionState {
  status: 'disconnected' | 'connecting' | 'connected' | 'error';
  currentProfile?: ConnectionProfile;
  error?: string;
  latency?: number;
  lastConnectedAt?: number;
}
