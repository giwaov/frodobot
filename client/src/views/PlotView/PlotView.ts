import {
  SciChartSurface,
  NumericAxis,
  FastLineRenderableSeries,
  XyDataSeries,
  EAxisAlignment,
  NumberRange,
  ZoomPanModifier,
  MouseWheelZoomModifier,
  ZoomExtentsModifier,
  EAutoRange,
  CursorModifier,
  LegendModifier,
  ELegendOrientation,
  ELegendPlacement,
} from 'scichart/index.dev.mjs';
import { View } from '../View';
import { SensorData } from '../../types';

/**
 * PlotView - Real-time plotting using SciChart
 * Displays wheel encoder RPM data and odometry velocities for control tuning and analysis
 */
export class PlotView implements View {
  private container: HTMLElement;
  private isActive = false;
  private isInitialized = false;

  // SciChart surfaces (charts)
  private rpmChart?: SciChartSurface;
  private velocityChart?: SciChartSurface;

  // Data series for each line
  private rpmDataSeries: Map<string, XyDataSeries> = new Map();
  private velocityDataSeries: Map<string, XyDataSeries> = new Map();

  // Configuration
  private maxDataPoints = 500; // Keep last 500 data points
  private timeWindow = 30; // 30 seconds of data visible
  private startTime = 0; // Reference time for relative timestamps

  constructor(container: HTMLElement) {
    this.container = container;
    this.setupContainer();
  }

  private setupContainer(): void {
    // Create container structure
    this.container.innerHTML = `
      <div style="padding: 20px; background: #0a0e27; height: 100%; overflow-y: auto;">
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Motor RPM (Wheel Encoders)</h3>
          <div id="rpmPlot" style="width: 100%; height: 300px;"></div>
        </div>
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Odometry Velocities</h3>
          <div id="velocityPlot" style="width: 100%; height: 300px;"></div>
        </div>
      </div>
    `;
  }

  private async initializePlots(): Promise<void> {
    if (this.isInitialized) return;

    console.log('Initializing SciChart plots...');

    try {
      // Configure SciChart to load WASM from local server
      SciChartSurface.configure({ wasmUrl: '/static/scichart2d.wasm' });

      // Initialize SciChart license (use community license for development)
      // Note: Replace with your actual license key if you have one
      await SciChartSurface.setRuntimeLicenseKey('');

      // Create both charts
      await this.createRPMChart();
      await this.createVelocityChart();

      this.isInitialized = true;
      console.log('SciChart plots initialized successfully');
    } catch (error) {
      console.error('Failed to initialize SciChart:', error);
    }
  }

  private async createRPMChart(): Promise<void> {
    const chartDiv = document.getElementById('rpmPlot') as HTMLDivElement;
    if (!chartDiv) {
      console.error('RPM plot container not found');
      return;
    }

    // Create the chart surface
    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);

    this.rpmChart = sciChartSurface;

    // Create X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: {
        borderTop: 1,
        color: '#2a2e4a',
      },
      majorGridLineStyle: {
        strokeThickness: 1,
        color: '#2a2e4a',
      },
      minorGridLineStyle: {
        strokeThickness: 1,
        color: '#1a1e3a',
      },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Create Y axis (RPM)
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'RPM',
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: {
        borderRight: 1,
        color: '#2a2e4a',
      },
      majorGridLineStyle: {
        strokeThickness: 1,
        color: '#2a2e4a',
      },
      minorGridLineStyle: {
        strokeThickness: 1,
        color: '#1a1e3a',
      },
    });
    sciChartSurface.yAxes.add(yAxis);

    // Create data series for each motor
    const motors = [
      { key: 'fl', name: 'Front Left', color: '#4ade80' },
      { key: 'fr', name: 'Front Right', color: '#60a5fa' },
      { key: 'bl', name: 'Back Left', color: '#fbbf24' },
      { key: 'br', name: 'Back Right', color: '#f87171' },
    ];

    for (const motor of motors) {
      // Create data series
      const dataSeries = new XyDataSeries(wasmContext, {
        dataSeriesName: motor.name,
      });
      this.rpmDataSeries.set(motor.key, dataSeries);

      // Create renderable series (the line)
      const lineSeries = new FastLineRenderableSeries(wasmContext, {
        dataSeries,
        stroke: motor.color,
        strokeThickness: 2,
      });
      sciChartSurface.renderableSeries.add(lineSeries);
    }

    // Add chart modifiers for interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({
        showTooltip: true,
        axisLabelFill: '#1a1e3a',
        axisLabelStroke: '#2a2e4a',
        crosshairStroke: '#60a5fa',
      }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createVelocityChart(): Promise<void> {
    const chartDiv = document.getElementById('velocityPlot') as HTMLDivElement;
    if (!chartDiv) {
      console.error('Velocity plot container not found');
      return;
    }

    // Create the chart surface
    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);

    this.velocityChart = sciChartSurface;

    // Create X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: {
        borderTop: 1,
        color: '#2a2e4a',
      },
      majorGridLineStyle: {
        strokeThickness: 1,
        color: '#2a2e4a',
      },
      minorGridLineStyle: {
        strokeThickness: 1,
        color: '#1a1e3a',
      },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Create Y axis (Linear velocity)
    const yAxisLinear = new NumericAxis(wasmContext, {
      id: 'linear',
      axisTitle: 'Linear Velocity (m/s)',
      axisAlignment: EAxisAlignment.Left,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#4ade80' },
      axisTitleStyle: { color: '#4ade80' },
      axisBorder: {
        borderRight: 1,
        color: '#2a2e4a',
      },
      majorGridLineStyle: {
        strokeThickness: 1,
        color: '#2a2e4a',
      },
      minorGridLineStyle: {
        strokeThickness: 1,
        color: '#1a1e3a',
      },
    });
    sciChartSurface.yAxes.add(yAxisLinear);

    // Create Y axis (Angular velocity)
    const yAxisAngular = new NumericAxis(wasmContext, {
      id: 'angular',
      axisTitle: 'Angular Velocity (rad/s)',
      axisAlignment: EAxisAlignment.Right,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#f87171' },
      axisTitleStyle: { color: '#f87171' },
      axisBorder: {
        borderLeft: 1,
        color: '#2a2e4a',
      },
      majorGridLineStyle: {
        strokeThickness: 0,
        color: 'transparent',
      },
      minorGridLineStyle: {
        strokeThickness: 0,
        color: 'transparent',
      },
    });
    sciChartSurface.yAxes.add(yAxisAngular);

    // Create data series for linear velocity
    const linearDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Linear Velocity (m/s)',
    });
    this.velocityDataSeries.set('linear', linearDataSeries);

    const linearLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: linearDataSeries,
      stroke: '#4ade80',
      strokeThickness: 2,
      yAxisId: 'linear',
    });
    sciChartSurface.renderableSeries.add(linearLineSeries);

    // Create data series for angular velocity
    const angularDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Angular Velocity (rad/s)',
    });
    this.velocityDataSeries.set('angular', angularDataSeries);

    const angularLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: angularDataSeries,
      stroke: '#f87171',
      strokeThickness: 2,
      yAxisId: 'angular',
    });
    sciChartSurface.renderableSeries.add(angularLineSeries);

    // Add chart modifiers for interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({
        showTooltip: true,
        axisLabelFill: '#1a1e3a',
        axisLabelStroke: '#2a2e4a',
        crosshairStroke: '#60a5fa',
      }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private updateRPMPlot(data: SensorData): void {
    if (!this.rpmChart) return;

    // Extract RPM data - RPMs format: [[fl, fr, bl, br, timestamp], ...]
    if (data.rpms && data.rpms.length > 0) {
      const rpmData = data.rpms[0];

      // Set start time on first data point
      if (this.startTime === 0) {
        this.startTime = data.timestamp;
      }

      const relativeTime = data.timestamp - this.startTime;

      // Append data to each motor's series
      const motorKeys = ['fl', 'fr', 'bl', 'br'];
      motorKeys.forEach((key, index) => {
        const series = this.rpmDataSeries.get(key);
        if (series) {
          series.append(relativeTime, rpmData[index]);

          // Trim old data to maintain maxDataPoints
          if (series.count() > this.maxDataPoints) {
            const removeCount = series.count() - this.maxDataPoints;
            series.removeRange(0, removeCount);
          }
        }
      });

      // Update X axis to show scrolling time window
      const xAxis = this.rpmChart.xAxes.get(0);
      if (xAxis && relativeTime > this.timeWindow) {
        xAxis.visibleRange = new NumberRange(
          relativeTime - this.timeWindow,
          relativeTime
        );
      }
    }
  }

  private updateVelocityPlot(data: SensorData): void {
    if (!this.velocityChart) return;

    // Set start time on first data point
    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    // Append linear velocity data
    const linearSeries = this.velocityDataSeries.get('linear');
    if (linearSeries) {
      linearSeries.append(relativeTime, data.odom_linear_vel);

      // Trim old data
      if (linearSeries.count() > this.maxDataPoints) {
        const removeCount = linearSeries.count() - this.maxDataPoints;
        linearSeries.removeRange(0, removeCount);
      }
    }

    // Append angular velocity data
    const angularSeries = this.velocityDataSeries.get('angular');
    if (angularSeries) {
      angularSeries.append(relativeTime, data.odom_angular_vel);

      // Trim old data
      if (angularSeries.count() > this.maxDataPoints) {
        const removeCount = angularSeries.count() - this.maxDataPoints;
        angularSeries.removeRange(0, removeCount);
      }
    }

    // Update X axis to show scrolling time window
    const xAxis = this.velocityChart.xAxes.get(0);
    if (xAxis && relativeTime > this.timeWindow) {
      xAxis.visibleRange = new NumberRange(
        relativeTime - this.timeWindow,
        relativeTime
      );
    }
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';

    // Initialize plots on first activation (when container is visible)
    if (!this.isInitialized) {
      // Delay to ensure container dimensions are calculated
      setTimeout(() => {
        this.initializePlots().catch((error) => {
          console.error('Failed to initialize plots:', error);
        });
      }, 100);
    }
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.container.style.display = 'none';
  }

  public onDataUpdate(data: SensorData): void {
    if (!this.isActive || !this.isInitialized) return;

    this.updateRPMPlot(data);
    this.updateVelocityPlot(data);
  }

  public dispose(): void {
    this.onDeactivate();

    // Dispose of SciChart resources
    this.rpmChart?.delete();
    this.velocityChart?.delete();

    this.rpmDataSeries.clear();
    this.velocityDataSeries.clear();
  }
}
