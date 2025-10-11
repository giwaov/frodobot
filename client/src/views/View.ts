import { SensorData } from '../types';

/**
 * Base interface for dashboard views
 */
export interface View {
  /**
   * Called when the view becomes active
   */
  onActivate(): void;

  /**
   * Called when the view becomes inactive
   */
  onDeactivate(): void;

  /**
   * Called when new sensor data arrives
   */
  onDataUpdate(data: SensorData): void;

  /**
   * Clean up resources
   */
  dispose(): void;
}
