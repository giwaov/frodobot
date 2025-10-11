import { View } from './View';
import { SensorData } from '../types';

/**
 * Manages switching between different dashboard views
 */
export class ViewManager {
  private views: Map<string, View> = new Map();
  private activeViewId: string | null = null;

  /**
   * Register a view with a unique ID
   */
  public registerView(id: string, view: View): void {
    this.views.set(id, view);
  }

  /**
   * Switch to a different view
   */
  public switchToView(id: string): void {
    if (!this.views.has(id)) {
      console.error(`View "${id}" not found`);
      return;
    }

    // Deactivate current view
    if (this.activeViewId !== null) {
      const currentView = this.views.get(this.activeViewId);
      if (currentView) {
        currentView.onDeactivate();
      }
    }

    // Activate new view
    this.activeViewId = id;
    const newView = this.views.get(id);
    if (newView) {
      newView.onActivate();
    }
  }

  /**
   * Get the currently active view ID
   */
  public getActiveViewId(): string | null {
    return this.activeViewId;
  }

  /**
   * Update all views with new sensor data
   * Only the active view will actually render, but all views receive the data
   */
  public updateData(data: SensorData): void {
    if (this.activeViewId !== null) {
      const activeView = this.views.get(this.activeViewId);
      if (activeView) {
        activeView.onDataUpdate(data);
      }
    }
  }

  /**
   * Clean up all views
   */
  public dispose(): void {
    this.views.forEach(view => view.dispose());
    this.views.clear();
    this.activeViewId = null;
  }
}
