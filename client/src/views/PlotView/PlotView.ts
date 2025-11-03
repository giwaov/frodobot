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
 * PlotView - Comprehensive real-time plotting using SciChart
 * Displays motor RPM, odometry, state estimation, and GPS data
 */
export class PlotView implements View {
  private container: HTMLElement;
  private isActive = false;
  private isInitialized = false;

  // SciChart surfaces (charts)
  private rpmChart?: SciChartSurface;
  private velocityChart?: SciChartSurface;
  private positionXYChart?: SciChartSurface;
  private positionTimeChart?: SciChartSurface;
  private gpsCoordChart?: SciChartSurface;
  private estimatedVelChart?: SciChartSurface;
  private uncertaintyChart?: SciChartSurface;
  private gpsAccuracyChart?: SciChartSurface;

  // Data series for each line
  private rpmDataSeries: Map<string, XyDataSeries> = new Map();
  private velocityDataSeries: Map<string, XyDataSeries> = new Map();
  private positionXYDataSeries?: XyDataSeries;
  private positionXYCurrentDataSeries?: XyDataSeries;
  private headingArrowSvg?: SVGSVGElement;
  private positionTimeDataSeries: Map<string, XyDataSeries> = new Map();
  private gpsCoordDataSeries: Map<string, XyDataSeries> = new Map();
  private estimatedVelDataSeries: Map<string, XyDataSeries> = new Map();
  private uncertaintyDataSeries?: XyDataSeries;
  private gpsAccuracyDataSeries: Map<string, XyDataSeries> = new Map();

  // Configuration
  private maxDataPoints = 500; // Keep last 500 data points in follow mode
  private timeWindow = 30; // 30 seconds of data visible in follow mode
  private startTime = 0; // Reference time for relative timestamps
  private followMode = true; // Follow mode vs all data mode
  private sampleCount = 0; // Total samples received

  constructor(container: HTMLElement) {
    this.container = container;
    this.setupContainer();
  }

  private setupContainer(): void {
    // Create container structure with all plots
    this.container.innerHTML = `
      <div style="padding: 20px; background: #0a0e27; height: 100%; overflow-y: auto;">

        <!-- Plot Controls -->
        <div style="background: #151b35; padding: 15px; border-radius: 8px; margin-bottom: 20px; border: 2px solid #667eea;">
          <div style="display: flex; align-items: center; gap: 20px; flex-wrap: wrap;">
            <div style="display: flex; align-items: center; gap: 10px;">
              <button id="plotModeToggle" style="padding: 8px 16px; background: #667eea; color: white; border: none; border-radius: 4px; cursor: pointer; font-family: monospace; font-size: 12px; font-weight: bold;">
                Follow Mode
              </button>
              <span style="color: #a0a0a0; font-size: 12px;">Current mode: <span id="plotModeText" style="color: #4ade80;">Follow</span></span>
            </div>

            <div id="timeWindowControl" style="display: flex; align-items: center; gap: 10px;">
              <label style="color: #a0a0a0; font-size: 12px;">Time Window:</label>
              <input type="range" id="timeWindowSlider" min="10" max="300" value="30" step="10" style="width: 150px;">
              <span id="timeWindowValue" style="color: #e0e0e0; font-size: 12px; min-width: 40px;">30s</span>
            </div>

            <div style="display: flex; align-items: center; gap: 10px;">
              <span style="color: #a0a0a0; font-size: 12px;">Samples: <span id="sampleCount" style="color: #e0e0e0;">0</span></span>
            </div>

            <div style="margin-left: auto; display: flex; gap: 10px;">
              <button id="plotClear" style="padding: 8px 16px; background: #dc2626; color: white; border: none; border-radius: 4px; cursor: pointer; font-family: monospace; font-size: 12px;">
                Clear All
              </button>
            </div>
          </div>
        </div>

        <h2 style="color: #667eea; margin-bottom: 20px; font-size: 20px;">State Estimation & GPS Plots</h2>

        <!-- LibSurvive Tracker Position Plot -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">LibSurvive Tracker Position (X-Y Path)</h3>
          <div id="positionXYPlot" style="width: 100%; height: 400px;"></div>
        </div>

        <!-- Position vs Time -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Position over Time (Local Frame)</h3>
          <div id="positionTimePlot" style="width: 100%; height: 300px;"></div>
        </div>

        <!-- GPS Coordinates -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">GPS Coordinates (Lat/Lon)</h3>
          <div id="gpsCoordPlot" style="width: 100%; height: 300px;"></div>
        </div>

        <!-- Estimated Velocities -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Estimated Velocities (Vx, Vy)</h3>
          <div id="estimatedVelPlot" style="width: 100%; height: 300px;"></div>
        </div>

        <!-- Position Uncertainty -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Position Uncertainty (Std Dev)</h3>
          <div id="uncertaintyPlot" style="width: 100%; height: 300px;"></div>
        </div>

        <!-- GPS Accuracy -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">GPS Accuracy (HPE & HDOP)</h3>
          <div id="gpsAccuracyPlot" style="width: 100%; height: 300px;"></div>
        </div>

        <h2 style="color: #667eea; margin-bottom: 20px; margin-top: 40px; font-size: 20px;">Motor & Odometry Plots</h2>

        <!-- Motor RPM -->
        <div style="margin-bottom: 30px;">
          <h3 style="color: #a0a0a0; margin-bottom: 10px; font-size: 16px;">Motor RPM (Wheel Encoders)</h3>
          <div id="rpmPlot" style="width: 100%; height: 300px;"></div>
        </div>

        <!-- Odometry Velocities -->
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

      // Initialize SciChart license
      await SciChartSurface.setRuntimeLicenseKey('');

      // Create all charts
      await this.createPositionXYChart();
      await this.createPositionTimeChart();
      await this.createGPSCoordChart();
      await this.createEstimatedVelChart();
      await this.createUncertaintyChart();
      await this.createGPSAccuracyChart();
      await this.createRPMChart();
      await this.createVelocityChart();

      // Setup control event listeners
      this.setupControlListeners();

      this.isInitialized = true;
      console.log('SciChart plots initialized successfully');
    } catch (error) {
      console.error('Failed to initialize SciChart:', error);
    }
  }

  private setupControlListeners(): void {
    // Mode toggle button
    const modeToggleBtn = this.container.querySelector('#plotModeToggle') as HTMLButtonElement;
    const modeText = this.container.querySelector('#plotModeText') as HTMLSpanElement;
    const timeWindowControl = this.container.querySelector('#timeWindowControl') as HTMLDivElement;

    if (modeToggleBtn) {
      modeToggleBtn.addEventListener('click', () => {
        this.followMode = !this.followMode;
        modeToggleBtn.textContent = this.followMode ? 'Follow Mode' : 'All Data Mode';
        modeToggleBtn.style.background = this.followMode ? '#667eea' : '#059669';

        if (modeText) {
          modeText.textContent = this.followMode ? 'Follow' : 'All Data';
          modeText.style.color = this.followMode ? '#4ade80' : '#60a5fa';
        }

        // Show/hide time window control based on mode
        if (timeWindowControl) {
          timeWindowControl.style.display = this.followMode ? 'flex' : 'none';
        }

        // Update all plots to reflect mode change
        this.updatePlotModes();
      });
    }

    // Time window slider
    const timeWindowSlider = this.container.querySelector('#timeWindowSlider') as HTMLInputElement;
    const timeWindowValue = this.container.querySelector('#timeWindowValue') as HTMLSpanElement;

    if (timeWindowSlider && timeWindowValue) {
      timeWindowSlider.addEventListener('input', (e) => {
        const target = e.target as HTMLInputElement;
        this.timeWindow = parseInt(target.value);
        timeWindowValue.textContent = `${this.timeWindow}s`;
      });

      timeWindowSlider.addEventListener('change', () => {
        // Update all time-based plots with new window
        this.updatePlotModes();
      });
    }

    // Clear button
    const clearBtn = this.container.querySelector('#plotClear') as HTMLButtonElement;
    if (clearBtn) {
      clearBtn.addEventListener('click', () => {
        this.clearAllPlots();
      });
    }
  }

  private updatePlotModes(): void {
    if (!this.isInitialized) return;

    // Update 2D position plot
    if (this.positionXYChart) {
      const xAxis = this.positionXYChart.xAxes.get(0);
      const yAxis = this.positionXYChart.yAxes.get(0);

      if (this.followMode) {
        // In follow mode, maintain current view
        xAxis.autoRange = EAutoRange.Never;
        yAxis.autoRange = EAutoRange.Never;
      } else {
        // In all data mode, auto-range to show everything
        xAxis.autoRange = EAutoRange.Always;
        yAxis.autoRange = EAutoRange.Always;
      }
    }

    // Update all time-series plots
    const timeSeriesCharts = [
      this.positionTimeChart,
      this.gpsCoordChart,
      this.estimatedVelChart,
      this.uncertaintyChart,
      this.gpsAccuracyChart,
      this.rpmChart,
      this.velocityChart,
    ];

    for (const chart of timeSeriesCharts) {
      if (chart) {
        const xAxis = chart.xAxes.get(0);
        if (xAxis) {
          if (this.followMode) {
            // Follow mode: use time window
            xAxis.autoRange = EAutoRange.Never;
            const currentTime = this.getCurrentTime();
            if (currentTime > this.timeWindow) {
              xAxis.visibleRange = new NumberRange(
                currentTime - this.timeWindow,
                currentTime
              );
            }
          } else {
            // All data mode: show everything
            xAxis.autoRange = EAutoRange.Always;
          }
        }
      }
    }
  }

  private getCurrentTime(): number {
    return this.startTime > 0 ? Date.now() / 1000 - this.startTime : 0;
  }

  private clearAllPlots(): void {
    // Clear all data series
    this.positionXYDataSeries?.clear();
    this.positionXYCurrentDataSeries?.clear();

    this.positionTimeDataSeries.forEach(series => series.clear());
    this.gpsCoordDataSeries.forEach(series => series.clear());
    this.estimatedVelDataSeries.forEach(series => series.clear());
    this.uncertaintyDataSeries?.clear();
    this.gpsAccuracyDataSeries.forEach(series => series.clear());
    this.rpmDataSeries.forEach(series => series.clear());
    this.velocityDataSeries.forEach(series => series.clear());

    // Reset time reference
    this.startTime = 0;
    this.sampleCount = 0;

    // Update sample count display
    const sampleCountEl = this.container.querySelector('#sampleCount') as HTMLSpanElement;
    if (sampleCountEl) {
      sampleCountEl.textContent = '0';
    }

    console.log('All plots cleared');
  }

  private async createPositionXYChart(): Promise<void> {
    const chartDiv = document.getElementById('positionXYPlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.positionXYChart = sciChartSurface;

    // X axis (meters East) - Fixed range -2 to 2 meters
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'X - East (m)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(-2, 2),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (meters North) - Fixed range -2 to 2 meters
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Y - North (m)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(-2, 2),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxis);

    // Create line plot for position trail
    const dataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Tracker Path',
    });
    this.positionXYDataSeries = dataSeries;

    const lineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries,
      stroke: '#667eea',
      strokeThickness: 3,
    });
    sciChartSurface.renderableSeries.add(lineSeries);

    // Create a line series for current position indicator (with point marker, no line)
    const currentPositionSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Current Position',
    });
    this.positionXYCurrentDataSeries = currentPositionSeries;

    const currentPositionLine = new FastLineRenderableSeries(wasmContext, {
      dataSeries: currentPositionSeries,
      stroke: 'transparent',
      strokeThickness: 0,
    });
    sciChartSurface.renderableSeries.add(currentPositionLine);

    // Create SVG overlay for heading indicator
    this.createHeadingArrowOverlay(chartDiv);

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({
        showTooltip: true,
        axisLabelFill: '#1a1e3a',
        axisLabelStroke: '#2a2e4a',
        crosshairStroke: '#60a5fa',
      })
    );
  }

  private createHeadingArrowOverlay(chartDiv: HTMLDivElement): void {
    // Create SVG overlay positioned absolutely over the chart
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.style.position = 'absolute';
    svg.style.top = '0';
    svg.style.left = '0';
    svg.style.width = '100%';
    svg.style.height = '100%';
    svg.style.pointerEvents = 'none';  // Allow mouse events to pass through to chart
    svg.style.zIndex = '10';  // Place above chart

    // Create arrow group
    const arrowGroup = document.createElementNS('http://www.w3.org/2000/svg', 'g');
    arrowGroup.setAttribute('id', 'headingArrow');
    arrowGroup.style.display = 'none';  // Hidden until we have data

    // Create arrow shaft (line)
    const arrowLine = document.createElementNS('http://www.w3.org/2000/svg', 'line');
    arrowLine.setAttribute('x1', '0');
    arrowLine.setAttribute('y1', '0');
    arrowLine.setAttribute('x2', '30');  // 30px length in SVG space
    arrowLine.setAttribute('y2', '0');
    arrowLine.setAttribute('stroke', '#f59e0b');
    arrowLine.setAttribute('stroke-width', '3');
    arrowLine.setAttribute('stroke-linecap', 'round');

    // Create arrowhead (triangle)
    const arrowHead = document.createElementNS('http://www.w3.org/2000/svg', 'polygon');
    arrowHead.setAttribute('points', '30,0 22,-5 22,5');  // Triangle at the tip
    arrowHead.setAttribute('fill', '#f59e0b');
    arrowHead.setAttribute('stroke', '#f59e0b');
    arrowHead.setAttribute('stroke-width', '1');

    // Create arrow tail (circle at base)
    const arrowTail = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
    arrowTail.setAttribute('cx', '0');
    arrowTail.setAttribute('cy', '0');
    arrowTail.setAttribute('r', '4');
    arrowTail.setAttribute('fill', '#f59e0b');
    arrowTail.setAttribute('stroke', '#fff');
    arrowTail.setAttribute('stroke-width', '1.5');

    arrowGroup.appendChild(arrowLine);
    arrowGroup.appendChild(arrowHead);
    arrowGroup.appendChild(arrowTail);
    svg.appendChild(arrowGroup);

    // Add SVG to chart container
    chartDiv.style.position = 'relative';  // Ensure container is positioned
    chartDiv.appendChild(svg);

    this.headingArrowSvg = svg;
  }

  private async createPositionTimeChart(): Promise<void> {
    const chartDiv = document.getElementById('positionTimePlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.positionTimeChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (position in meters)
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Position (m)',
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxis);

    // Create series for X and Y positions
    const positions = [
      { key: 'x', name: 'X (East)', color: '#4ade80' },
      { key: 'y', name: 'Y (North)', color: '#60a5fa' },
    ];

    for (const pos of positions) {
      const dataSeries = new XyDataSeries(wasmContext, {
        dataSeriesName: pos.name,
      });
      this.positionTimeDataSeries.set(pos.key, dataSeries);

      const lineSeries = new FastLineRenderableSeries(wasmContext, {
        dataSeries,
        stroke: pos.color,
        strokeThickness: 2,
      });
      sciChartSurface.renderableSeries.add(lineSeries);
    }

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createGPSCoordChart(): Promise<void> {
    const chartDiv = document.getElementById('gpsCoordPlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.gpsCoordChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Dual Y axes for lat and lon
    const yAxisLat = new NumericAxis(wasmContext, {
      id: 'lat',
      axisTitle: 'Latitude (°)',
      axisAlignment: EAxisAlignment.Left,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#fbbf24' },
      axisTitleStyle: { color: '#fbbf24' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxisLat);

    const yAxisLon = new NumericAxis(wasmContext, {
      id: 'lon',
      axisTitle: 'Longitude (°)',
      axisAlignment: EAxisAlignment.Right,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#f87171' },
      axisTitleStyle: { color: '#f87171' },
      axisBorder: { borderLeft: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
      minorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
    });
    sciChartSurface.yAxes.add(yAxisLon);

    // Latitude series
    const latDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Latitude',
    });
    this.gpsCoordDataSeries.set('lat', latDataSeries);
    const latLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: latDataSeries,
      stroke: '#fbbf24',
      strokeThickness: 2,
      yAxisId: 'lat',
    });
    sciChartSurface.renderableSeries.add(latLineSeries);

    // Longitude series
    const lonDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Longitude',
    });
    this.gpsCoordDataSeries.set('lon', lonDataSeries);
    const lonLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: lonDataSeries,
      stroke: '#f87171',
      strokeThickness: 2,
      yAxisId: 'lon',
    });
    sciChartSurface.renderableSeries.add(lonLineSeries);

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createEstimatedVelChart(): Promise<void> {
    const chartDiv = document.getElementById('estimatedVelPlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.estimatedVelChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (velocity)
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Velocity (m/s)',
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxis);

    // Create series for Vx and Vy
    const velocities = [
      { key: 'vx', name: 'Vx (East)', color: '#4ade80' },
      { key: 'vy', name: 'Vy (North)', color: '#60a5fa' },
    ];

    for (const vel of velocities) {
      const dataSeries = new XyDataSeries(wasmContext, {
        dataSeriesName: vel.name,
      });
      this.estimatedVelDataSeries.set(vel.key, dataSeries);

      const lineSeries = new FastLineRenderableSeries(wasmContext, {
        dataSeries,
        stroke: vel.color,
        strokeThickness: 2,
      });
      sciChartSurface.renderableSeries.add(lineSeries);
    }

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createUncertaintyChart(): Promise<void> {
    const chartDiv = document.getElementById('uncertaintyPlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.uncertaintyChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (uncertainty in meters)
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Position Std Dev (m)',
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxis);

    // Create series for uncertainty
    const dataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'Position Uncertainty',
    });
    this.uncertaintyDataSeries = dataSeries;

    const lineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries,
      stroke: '#f87171',
      strokeThickness: 2,
    });
    sciChartSurface.renderableSeries.add(lineSeries);

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createGPSAccuracyChart(): Promise<void> {
    const chartDiv = document.getElementById('gpsAccuracyPlot') as HTMLDivElement;
    if (!chartDiv) return;

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.gpsAccuracyChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Dual Y axes for HPE and HDOP
    const yAxisHPE = new NumericAxis(wasmContext, {
      id: 'hpe',
      axisTitle: 'HPE (m)',
      axisAlignment: EAxisAlignment.Left,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#fbbf24' },
      axisTitleStyle: { color: '#fbbf24' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxisHPE);

    const yAxisHDOP = new NumericAxis(wasmContext, {
      id: 'hdop',
      axisTitle: 'HDOP',
      axisAlignment: EAxisAlignment.Right,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#60a5fa' },
      axisTitleStyle: { color: '#60a5fa' },
      axisBorder: { borderLeft: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
      minorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
    });
    sciChartSurface.yAxes.add(yAxisHDOP);

    // HPE series
    const hpeDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'HPE (Horizontal Position Error)',
    });
    this.gpsAccuracyDataSeries.set('hpe', hpeDataSeries);
    const hpeLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: hpeDataSeries,
      stroke: '#fbbf24',
      strokeThickness: 2,
      yAxisId: 'hpe',
    });
    sciChartSurface.renderableSeries.add(hpeLineSeries);

    // HDOP series
    const hdopDataSeries = new XyDataSeries(wasmContext, {
      dataSeriesName: 'HDOP',
    });
    this.gpsAccuracyDataSeries.set('hdop', hdopDataSeries);
    const hdopLineSeries = new FastLineRenderableSeries(wasmContext, {
      dataSeries: hdopDataSeries,
      stroke: '#60a5fa',
      strokeThickness: 2,
      yAxisId: 'hdop',
    });
    sciChartSurface.renderableSeries.add(hdopLineSeries);

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private async createRPMChart(): Promise<void> {
    const chartDiv = document.getElementById('rpmPlot') as HTMLDivElement;
    if (!chartDiv) {
      console.error('RPM plot container not found');
      return;
    }

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.rpmChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (RPM)
    const yAxis = new NumericAxis(wasmContext, {
      axisTitle: 'RPM',
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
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
      const dataSeries = new XyDataSeries(wasmContext, {
        dataSeriesName: motor.name,
      });
      this.rpmDataSeries.set(motor.key, dataSeries);

      const lineSeries = new FastLineRenderableSeries(wasmContext, {
        dataSeries,
        stroke: motor.color,
        strokeThickness: 2,
      });
      sciChartSurface.renderableSeries.add(lineSeries);
    }

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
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

    const { sciChartSurface, wasmContext } = await SciChartSurface.create(chartDiv);
    this.velocityChart = sciChartSurface;

    // X axis (time)
    const xAxis = new NumericAxis(wasmContext, {
      axisTitle: 'Time (s)',
      autoRange: EAutoRange.Never,
      visibleRange: new NumberRange(0, this.timeWindow),
      labelStyle: { color: '#a0a0a0' },
      axisTitleStyle: { color: '#a0a0a0' },
      axisBorder: { borderTop: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.xAxes.add(xAxis);

    // Y axis (Linear velocity)
    const yAxisLinear = new NumericAxis(wasmContext, {
      id: 'linear',
      axisTitle: 'Linear Velocity (m/s)',
      axisAlignment: EAxisAlignment.Left,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#4ade80' },
      axisTitleStyle: { color: '#4ade80' },
      axisBorder: { borderRight: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 1, color: '#2a2e4a' },
      minorGridLineStyle: { strokeThickness: 1, color: '#1a1e3a' },
    });
    sciChartSurface.yAxes.add(yAxisLinear);

    // Y axis (Angular velocity)
    const yAxisAngular = new NumericAxis(wasmContext, {
      id: 'angular',
      axisTitle: 'Angular Velocity (rad/s)',
      axisAlignment: EAxisAlignment.Right,
      autoRange: EAutoRange.Always,
      labelStyle: { color: '#f87171' },
      axisTitleStyle: { color: '#f87171' },
      axisBorder: { borderLeft: 1, color: '#2a2e4a' },
      majorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
      minorGridLineStyle: { strokeThickness: 0, color: 'transparent' },
    });
    sciChartSurface.yAxes.add(yAxisAngular);

    // Linear velocity series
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

    // Angular velocity series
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

    // Add interactivity
    sciChartSurface.chartModifiers.add(
      new ZoomPanModifier(),
      new MouseWheelZoomModifier(),
      new ZoomExtentsModifier(),
      new CursorModifier({ showTooltip: true }),
      new LegendModifier({
        placement: ELegendPlacement.TopLeft,
        orientation: ELegendOrientation.Vertical,
        showCheckboxes: true,
        showSeriesMarkers: true,
      })
    );
  }

  private updatePositionXYPlot(data: SensorData): void {
    if (!this.positionXYChart || !this.positionXYDataSeries || !this.positionXYCurrentDataSeries) return;

    // Only plot if libsurvive has pose data with proper structure
    if (data.survive_pose?.has_data &&
        data.survive_pose.object &&
        data.survive_pose.object.position &&
        Array.isArray(data.survive_pose.object.position) &&
        data.survive_pose.object.position.length >= 2) {
      // Flip X and Y: plot Y on X-axis and -X on Y-axis
      const x = data.survive_pose.object.position[1];
      const y = -data.survive_pose.object.position[0];

      // Append to historical path trail
      this.positionXYDataSeries.append(x, y);

      // Update current position indicator (only keep one point)
      this.positionXYCurrentDataSeries.clear();
      this.positionXYCurrentDataSeries.append(x, y);

      // Update SVG heading indicator if rotation data is available
      if (this.headingArrowSvg && data.survive_pose.object.rotation &&
          Array.isArray(data.survive_pose.object.rotation) &&
          data.survive_pose.object.rotation.length >= 4) {
        // Quaternion format is [w, x, y, z] as documented in survive_client.go:74
        const [qw, qx, qy, qz] = data.survive_pose.object.rotation;

        // Convert quaternion to yaw angle in radians
        const heading_libsurvive = Math.atan2(2.0 * (qw * qz + qx * qy), 1.0 - 2.0 * (qy * qy + qz * qz));

        // Transform heading from LibSurvive frame to plot frame (+90 degrees)
        const heading = heading_libsurvive + Math.PI / 2.0;

        // Convert data coordinates to pixel coordinates
        const xAxis = this.positionXYChart.xAxes.get(0);
        const yAxis = this.positionXYChart.yAxes.get(0);
        const pixelX = xAxis.getCurrentCoordinateCalculator().getCoordinate(x);
        const pixelY = yAxis.getCurrentCoordinateCalculator().getCoordinate(y);

        // Update SVG arrow position and rotation
        const arrowGroup = this.headingArrowSvg.querySelector('#headingArrow') as SVGElement;
        if (arrowGroup) {
          arrowGroup.style.display = 'block';
          // Convert heading from radians to degrees, and flip Y axis for SVG coordinates
          const headingDegrees = -(heading * 180 / Math.PI);
          arrowGroup.setAttribute('transform', `translate(${pixelX}, ${pixelY}) rotate(${headingDegrees})`);
        }
      }

      // In follow mode, limit data points. In all data mode, keep everything
      if (this.followMode && this.positionXYDataSeries.count() > this.maxDataPoints) {
        const removeCount = this.positionXYDataSeries.count() - this.maxDataPoints;
        this.positionXYDataSeries.removeRange(0, removeCount);
      }
    }
  }

  private updatePositionTimePlot(data: SensorData): void {
    if (!this.positionTimeChart) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    if (data.est_initialized) {
      // Update X and Y position series
      const xSeries = this.positionTimeDataSeries.get('x');
      if (xSeries) {
        xSeries.append(relativeTime, data.est_x);
        // Only limit data in follow mode
        if (this.followMode && xSeries.count() > this.maxDataPoints) {
          xSeries.removeRange(0, xSeries.count() - this.maxDataPoints);
        }
      }

      const ySeries = this.positionTimeDataSeries.get('y');
      if (ySeries) {
        ySeries.append(relativeTime, data.est_y);
        // Only limit data in follow mode
        if (this.followMode && ySeries.count() > this.maxDataPoints) {
          ySeries.removeRange(0, ySeries.count() - this.maxDataPoints);
        }
      }

      // Update X axis - only in follow mode
      if (this.followMode) {
        const xAxis = this.positionTimeChart.xAxes.get(0);
        if (xAxis && relativeTime > this.timeWindow) {
          xAxis.visibleRange = new NumberRange(
            relativeTime - this.timeWindow,
            relativeTime
          );
        }
      }
    }
  }

  private updateGPSCoordPlot(data: SensorData): void {
    if (!this.gpsCoordChart) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    if (data.est_initialized) {
      // Update latitude series
      const latSeries = this.gpsCoordDataSeries.get('lat');
      if (latSeries) {
        latSeries.append(relativeTime, data.est_lat);
        if (this.followMode && latSeries.count() > this.maxDataPoints) {
          latSeries.removeRange(0, latSeries.count() - this.maxDataPoints);
        }
      }

      // Update longitude series
      const lonSeries = this.gpsCoordDataSeries.get('lon');
      if (lonSeries) {
        lonSeries.append(relativeTime, data.est_lon);
        if (this.followMode && lonSeries.count() > this.maxDataPoints) {
          lonSeries.removeRange(0, lonSeries.count() - this.maxDataPoints);
        }
      }

      // Update X axis - only in follow mode
      if (this.followMode) {
        const xAxis = this.gpsCoordChart.xAxes.get(0);
        if (xAxis && relativeTime > this.timeWindow) {
          xAxis.visibleRange = new NumberRange(
            relativeTime - this.timeWindow,
            relativeTime
          );
        }
      }
    }
  }

  private updateEstimatedVelPlot(data: SensorData): void {
    if (!this.estimatedVelChart) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    if (data.est_initialized) {
      // Update Vx series
      const vxSeries = this.estimatedVelDataSeries.get('vx');
      if (vxSeries) {
        vxSeries.append(relativeTime, data.est_vx);
        if (this.followMode && vxSeries.count() > this.maxDataPoints) {
          vxSeries.removeRange(0, vxSeries.count() - this.maxDataPoints);
        }
      }

      // Update Vy series
      const vySeries = this.estimatedVelDataSeries.get('vy');
      if (vySeries) {
        vySeries.append(relativeTime, data.est_vy);
        if (this.followMode && vySeries.count() > this.maxDataPoints) {
          vySeries.removeRange(0, vySeries.count() - this.maxDataPoints);
        }
      }

      // Update X axis - only in follow mode
      if (this.followMode) {
        const xAxis = this.estimatedVelChart.xAxes.get(0);
        if (xAxis && relativeTime > this.timeWindow) {
          xAxis.visibleRange = new NumberRange(
            relativeTime - this.timeWindow,
            relativeTime
          );
        }
      }
    }
  }

  private updateUncertaintyPlot(data: SensorData): void {
    if (!this.uncertaintyChart || !this.uncertaintyDataSeries) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    if (data.est_initialized) {
      this.uncertaintyDataSeries.append(relativeTime, data.est_uncertainty);

      // Limit data points - only in follow mode
      if (this.followMode && this.uncertaintyDataSeries.count() > this.maxDataPoints) {
        const removeCount = this.uncertaintyDataSeries.count() - this.maxDataPoints;
        this.uncertaintyDataSeries.removeRange(0, removeCount);
      }

      // Update X axis - only in follow mode
      if (this.followMode) {
        const xAxis = this.uncertaintyChart.xAxes.get(0);
        if (xAxis && relativeTime > this.timeWindow) {
          xAxis.visibleRange = new NumberRange(
            relativeTime - this.timeWindow,
            relativeTime
          );
        }
      }
    }
  }

  private updateGPSAccuracyPlot(data: SensorData): void {
    if (!this.gpsAccuracyChart) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    // Update HPE series
    const hpeSeries = this.gpsAccuracyDataSeries.get('hpe');
    if (hpeSeries) {
      hpeSeries.append(relativeTime, data.hpe);
      if (this.followMode && hpeSeries.count() > this.maxDataPoints) {
        hpeSeries.removeRange(0, hpeSeries.count() - this.maxDataPoints);
      }
    }

    // Update HDOP series
    const hdopSeries = this.gpsAccuracyDataSeries.get('hdop');
    if (hdopSeries) {
      hdopSeries.append(relativeTime, data.hdop);
      if (this.followMode && hdopSeries.count() > this.maxDataPoints) {
        hdopSeries.removeRange(0, hdopSeries.count() - this.maxDataPoints);
      }
    }

    // Update X axis - only in follow mode
    if (this.followMode) {
      const xAxis = this.gpsAccuracyChart.xAxes.get(0);
      if (xAxis && relativeTime > this.timeWindow) {
        xAxis.visibleRange = new NumberRange(
          relativeTime - this.timeWindow,
          relativeTime
        );
      }
    }
  }

  private updateRPMPlot(data: SensorData): void {
    if (!this.rpmChart) return;

    if (data.rpms && data.rpms.length > 0) {
      const rpmData = data.rpms[0];

      if (this.startTime === 0) {
        this.startTime = data.timestamp;
      }

      const relativeTime = data.timestamp - this.startTime;

      const motorKeys = ['fl', 'fr', 'bl', 'br'];
      motorKeys.forEach((key, index) => {
        const series = this.rpmDataSeries.get(key);
        if (series) {
          series.append(relativeTime, rpmData[index]);

          if (this.followMode && series.count() > this.maxDataPoints) {
            const removeCount = series.count() - this.maxDataPoints;
            series.removeRange(0, removeCount);
          }
        }
      });

      // Update X axis - only in follow mode
      if (this.followMode) {
        const xAxis = this.rpmChart.xAxes.get(0);
        if (xAxis && relativeTime > this.timeWindow) {
          xAxis.visibleRange = new NumberRange(
            relativeTime - this.timeWindow,
            relativeTime
          );
        }
      }
    }
  }

  private updateVelocityPlot(data: SensorData): void {
    if (!this.velocityChart) return;

    if (this.startTime === 0) {
      this.startTime = data.timestamp;
    }

    const relativeTime = data.timestamp - this.startTime;

    const linearSeries = this.velocityDataSeries.get('linear');
    if (linearSeries) {
      linearSeries.append(relativeTime, data.odom_linear_vel);

      if (this.followMode && linearSeries.count() > this.maxDataPoints) {
        const removeCount = linearSeries.count() - this.maxDataPoints;
        linearSeries.removeRange(0, removeCount);
      }
    }

    const angularSeries = this.velocityDataSeries.get('angular');
    if (angularSeries) {
      angularSeries.append(relativeTime, data.odom_angular_vel);

      if (this.followMode && angularSeries.count() > this.maxDataPoints) {
        const removeCount = angularSeries.count() - this.maxDataPoints;
        angularSeries.removeRange(0, removeCount);
      }
    }

    // Update X axis - only in follow mode
    if (this.followMode) {
      const xAxis = this.velocityChart.xAxes.get(0);
      if (xAxis && relativeTime > this.timeWindow) {
        xAxis.visibleRange = new NumberRange(
          relativeTime - this.timeWindow,
          relativeTime
        );
      }
    }
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.container.style.display = 'block';

    if (!this.isInitialized) {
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

    // Increment sample count and update display
    this.sampleCount++;
    const sampleCountEl = this.container.querySelector('#sampleCount') as HTMLSpanElement;
    if (sampleCountEl) {
      sampleCountEl.textContent = this.sampleCount.toString();
    }

    // Update all plots
    this.updatePositionXYPlot(data);
    this.updatePositionTimePlot(data);
    this.updateGPSCoordPlot(data);
    this.updateEstimatedVelPlot(data);
    this.updateUncertaintyPlot(data);
    this.updateGPSAccuracyPlot(data);
    this.updateRPMPlot(data);
    this.updateVelocityPlot(data);
  }

  public dispose(): void {
    this.onDeactivate();

    // Dispose of all SciChart resources
    this.rpmChart?.delete();
    this.velocityChart?.delete();
    this.positionXYChart?.delete();
    this.positionTimeChart?.delete();
    this.gpsCoordChart?.delete();
    this.estimatedVelChart?.delete();
    this.uncertaintyChart?.delete();
    this.gpsAccuracyChart?.delete();

    this.rpmDataSeries.clear();
    this.velocityDataSeries.clear();
    this.positionTimeDataSeries.clear();
    this.gpsCoordDataSeries.clear();
    this.estimatedVelDataSeries.clear();
    this.gpsAccuracyDataSeries.clear();
  }
}
